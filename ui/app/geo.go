package app

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type GeoResult struct {
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	City        string  `json:"city"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
}

var (
	geoCache   = make(map[string]*GeoResult)
	geoCacheMu sync.RWMutex
	geoClient  = &http.Client{Timeout: 10 * time.Second}
)

func isPrivateIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return true
	}
	if parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsUnspecified() || parsed.IsLinkLocalUnicast() {
		return true
	}
	return false
}

func (a *App) GeoLookupHosts(hosts []string) map[string]*GeoResult {
	results := make(map[string]*GeoResult)
	var resolvedIPs []string
	hostToIP := make(map[string]string)

	geoCacheMu.RLock()
	for _, h := range hosts {
		if h == "" {
			continue
		}
		if r, ok := geoCache[h]; ok {
			results[h] = r
			continue
		}
		addrs, err := net.LookupHost(h)
		if err != nil || len(addrs) == 0 {
			log.Printf("[geo] DNS resolve failed for %s: %v", h, err)
			continue
		}
		ip := addrs[0]
		if isPrivateIP(ip) {
			continue
		}
		if r, ok := geoCache[ip]; ok {
			results[h] = r
			geoCacheMu.RUnlock()
			geoCacheMu.Lock()
			geoCache[h] = r
			geoCacheMu.Unlock()
			geoCacheMu.RLock()
			continue
		}
		hostToIP[h] = ip
		resolvedIPs = append(resolvedIPs, ip)
	}
	geoCacheMu.RUnlock()

	if len(resolvedIPs) == 0 {
		return results
	}

	log.Printf("[geo] host batch: resolved %d hostnames to IPs, looking up", len(resolvedIPs))
	ipResults := a.GeoLookupBatch(resolvedIPs)

	geoCacheMu.Lock()
	for host, ip := range hostToIP {
		if r, ok := ipResults[ip]; ok {
			geoCache[host] = r
			results[host] = r
		}
	}
	geoCacheMu.Unlock()

	return results
}

func (a *App) GeoLookup(ip string) *GeoResult {
	if isPrivateIP(ip) {
		return nil
	}

	geoCacheMu.RLock()
	if r, ok := geoCache[ip]; ok {
		geoCacheMu.RUnlock()
		return r
	}
	geoCacheMu.RUnlock()

	resp, err := geoClient.Get(fmt.Sprintf("http://ip-api.com/json/%s?fields=status,lat,lon,city,country,countryCode", ip))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var data struct {
		Status      string  `json:"status"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
		City        string  `json:"city"`
		Country     string  `json:"country"`
		CountryCode string  `json:"countryCode"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.Status != "success" {
		return nil
	}

	result := &GeoResult{
		Lat:         data.Lat,
		Lon:         data.Lon,
		City:        data.City,
		Country:     data.Country,
		CountryCode: data.CountryCode,
	}

	geoCacheMu.Lock()
	geoCache[ip] = result
	geoCacheMu.Unlock()

	return result
}

func (a *App) GeoLookupBatch(ips []string) map[string]*GeoResult {
	results := make(map[string]*GeoResult)
	var uncached []string

	var skippedPrivate int
	geoCacheMu.RLock()
	for _, ip := range ips {
		if isPrivateIP(ip) {
			skippedPrivate++
			continue
		}
		if r, ok := geoCache[ip]; ok {
			results[ip] = r
		} else {
			uncached = append(uncached, ip)
		}
	}
	geoCacheMu.RUnlock()
	if skippedPrivate > 0 {
		log.Printf("[geo] batch: skipped %d private IPs, %d cached, %d to lookup", skippedPrivate, len(results), len(uncached))
	}

	if len(uncached) == 0 {
		return results
	}

	// ip-api.com batch: max 100 per request
	for i := 0; i < len(uncached); i += 100 {
		end := i + 100
		if end > len(uncached) {
			end = len(uncached)
		}
		chunk := uncached[i:end]

		type batchReq struct {
			Query  string `json:"query"`
			Fields string `json:"fields"`
		}
		batch := make([]batchReq, len(chunk))
		for j, ip := range chunk {
			batch[j] = batchReq{Query: ip, Fields: "status,lat,lon,city,country,countryCode,query"}
		}

		body, _ := json.Marshal(batch)
		log.Printf("[geo] batch lookup: %d IPs", len(chunk))
		resp, err := geoClient.Post("http://ip-api.com/batch", "application/json", strings.NewReader(string(body)))
		if err != nil {
			log.Printf("[geo] batch error: %v", err)
			continue
		}

		var items []struct {
			Status      string  `json:"status"`
			Query       string  `json:"query"`
			Lat         float64 `json:"lat"`
			Lon         float64 `json:"lon"`
			City        string  `json:"city"`
			Country     string  `json:"country"`
			CountryCode string  `json:"countryCode"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
			log.Printf("[geo] batch decode error: %v (status %d)", err, resp.StatusCode)
			resp.Body.Close()
			continue
		}
		resp.Body.Close()

		log.Printf("[geo] batch got %d results", len(items))
		geoCacheMu.Lock()
		for _, item := range items {
			if item.Status == "success" {
				r := &GeoResult{
					Lat:         item.Lat,
					Lon:         item.Lon,
					City:        item.City,
					Country:     item.Country,
					CountryCode: item.CountryCode,
				}
				geoCache[item.Query] = r
				results[item.Query] = r
			}
		}
		geoCacheMu.Unlock()
	}

	return results
}

func (a *App) GeoLookupHome() *GeoResult {
	geoCacheMu.RLock()
	if r, ok := geoCache["__home__"]; ok {
		geoCacheMu.RUnlock()
		return r
	}
	geoCacheMu.RUnlock()

	resp, err := geoClient.Get("http://ip-api.com/json/?fields=status,lat,lon,city,country,countryCode")
	if err != nil {
		log.Printf("[geo] home lookup error: %v", err)
		return &GeoResult{Lat: 51.5, Lon: -0.1}
	}
	defer resp.Body.Close()

	var data struct {
		Status      string  `json:"status"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
		City        string  `json:"city"`
		Country     string  `json:"country"`
		CountryCode string  `json:"countryCode"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.Status != "success" {
		return &GeoResult{Lat: 51.5, Lon: -0.1}
	}

	result := &GeoResult{
		Lat:         data.Lat,
		Lon:         data.Lon,
		City:        data.City,
		Country:     data.Country,
		CountryCode: data.CountryCode,
	}

	geoCacheMu.Lock()
	geoCache["__home__"] = result
	geoCacheMu.Unlock()

	return result
}
