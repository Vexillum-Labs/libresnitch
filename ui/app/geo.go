package app

import (
	"encoding/json"
	"fmt"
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
	geoClient  = &http.Client{Timeout: 3 * time.Second}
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

	geoCacheMu.RLock()
	for _, ip := range ips {
		if isPrivateIP(ip) {
			continue
		}
		if r, ok := geoCache[ip]; ok {
			results[ip] = r
		} else {
			uncached = append(uncached, ip)
		}
	}
	geoCacheMu.RUnlock()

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
		resp, err := geoClient.Post("http://ip-api.com/batch", "application/json", strings.NewReader(string(body)))
		if err != nil {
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
			resp.Body.Close()
			continue
		}
		resp.Body.Close()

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
