VERSION := 0.1.0-beta.1
DAEMON_BIN := libresnitch-daemon
UI_BIN := libresnitch-ui
BUILD_DIR := build
QUEUE_NUM ?= 100
DEFAULT_ACTION ?= allow

.PHONY: all daemon ui proto ebpf clean dev run stop

all: daemon ui

daemon:
	@mkdir -p $(BUILD_DIR)
	cd daemon/cmd && go build -ldflags "-X main.version=$(VERSION)" -o ../../$(BUILD_DIR)/$(DAEMON_BIN) .

ui:
	@mkdir -p $(BUILD_DIR)
	cd ui && wails build -tags webkit2_41
	rm -f $(BUILD_DIR)/$(UI_BIN)
	cp ui/build/bin/$(UI_BIN) $(BUILD_DIR)/$(UI_BIN)

ui-fallback:
	@mkdir -p $(BUILD_DIR)
	cd ui/frontend && npm install && npm run build
	cd ui && go build -tags webkit2_41 -ldflags "-X main.version=$(VERSION)" -o ../$(BUILD_DIR)/$(UI_BIN) .

proto:
	protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/daemon.proto

ebpf:
	cd ebpf_prog && make

dev:
	cd ui && wails dev -tags webkit2_41

run: all
	@echo "Starting LibreSnitch (queue=$(QUEUE_NUM), default-action=$(DEFAULT_ACTION))..."
	@echo "Press Ctrl+C to stop both daemon and UI."
	@trap 'kill 0; wait' EXIT INT TERM; \
	sudo $(BUILD_DIR)/$(DAEMON_BIN) --queue-num $(QUEUE_NUM) --default-action $(DEFAULT_ACTION) & \
	sleep 1; \
	$(BUILD_DIR)/$(UI_BIN) & \
	wait

stop:
	@-sudo pkill -f $(DAEMON_BIN) 2>/dev/null
	@-pkill -f $(UI_BIN) 2>/dev/null
	@-sudo iptables -D OUTPUT -j LIBRESNITCH 2>/dev/null
	@-sudo iptables -F LIBRESNITCH 2>/dev/null
	@-sudo iptables -X LIBRESNITCH 2>/dev/null
	@-sudo ip6tables -D OUTPUT -j LIBRESNITCH 2>/dev/null
	@-sudo ip6tables -F LIBRESNITCH 2>/dev/null
	@-sudo ip6tables -X LIBRESNITCH 2>/dev/null
	@-sudo iptables -t nat -D OUTPUT -j LIBRESNITCH_DNS 2>/dev/null
	@-sudo iptables -t nat -F LIBRESNITCH_DNS 2>/dev/null
	@-sudo iptables -t nat -X LIBRESNITCH_DNS 2>/dev/null
	@-sudo ip6tables -t nat -D OUTPUT -j LIBRESNITCH_DNS 2>/dev/null
	@-sudo ip6tables -t nat -F LIBRESNITCH_DNS 2>/dev/null
	@-sudo ip6tables -t nat -X LIBRESNITCH_DNS 2>/dev/null
	@echo "LibreSnitch stopped and iptables cleaned up."

clean:
	rm -rf $(BUILD_DIR)/
	rm -rf ui/build/
	rm -rf ui/frontend/dist
	rm -rf ui/frontend/node_modules

test:
	go test ./daemon/... ./internal/...

lint:
	go vet ./daemon/... ./internal/... ./proto/...
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

install:
	install -Dm755 $(BUILD_DIR)/$(DAEMON_BIN) /usr/local/bin/$(DAEMON_BIN)
	install -Dm755 $(BUILD_DIR)/$(UI_BIN) /usr/local/bin/$(UI_BIN)
	install -Dm644 scripts/libresnitch-daemon.service /etc/systemd/system/libresnitch-daemon.service
	install -Dm644 scripts/libresnitch-ui.desktop /usr/share/applications/libresnitch-ui.desktop
	install -Dm644 assets/icon.svg /usr/share/icons/hicolor/scalable/apps/libresnitch.svg
	install -Dm644 ui/appicon.png /usr/share/icons/hicolor/512x512/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-256.png /usr/share/icons/hicolor/256x256/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-128.png /usr/share/icons/hicolor/128x128/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-64.png /usr/share/icons/hicolor/64x64/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-48.png /usr/share/icons/hicolor/48x48/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-32.png /usr/share/icons/hicolor/32x32/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-24.png /usr/share/icons/hicolor/24x24/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-22.png /usr/share/icons/hicolor/22x22/apps/libresnitch.png
	install -Dm644 assets/icons/libresnitch-16.png /usr/share/icons/hicolor/16x16/apps/libresnitch.png
	install -dm755 /etc/libresnitch/rules
	-gtk-update-icon-cache -f /usr/share/icons/hicolor/ 2>/dev/null
	-xdg-icon-resource forceupdate 2>/dev/null
	@echo ""
	@echo "Installed. To enable on boot:"
	@echo "  sudo systemctl daemon-reload"
	@echo "  sudo systemctl enable --now libresnitch-daemon"
	@echo ""
	@echo "To auto-start the UI on login:"
	@echo "  cp scripts/libresnitch-ui-autostart.desktop ~/.config/autostart/"

uninstall:
	-systemctl stop libresnitch-daemon 2>/dev/null
	-systemctl disable libresnitch-daemon 2>/dev/null
	rm -f /usr/local/bin/$(DAEMON_BIN) /usr/local/bin/$(UI_BIN)
	rm -f /etc/systemd/system/libresnitch-daemon.service
	rm -f /usr/share/applications/libresnitch-ui.desktop
	rm -f /usr/share/icons/hicolor/scalable/apps/libresnitch.svg
	rm -f /usr/share/icons/hicolor/512x512/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/256x256/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/128x128/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/64x64/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/48x48/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/32x32/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/24x24/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/22x22/apps/libresnitch.png
	rm -f /usr/share/icons/hicolor/16x16/apps/libresnitch.png
	-gtk-update-icon-cache -f /usr/share/icons/hicolor/ 2>/dev/null
	systemctl daemon-reload
