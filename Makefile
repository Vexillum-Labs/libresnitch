VERSION := 0.1.0-dev
DAEMON_BIN := libresnitch-daemon
UI_BIN := libresnitch-ui

.PHONY: all daemon ui proto ebpf clean dev

all: proto daemon ui

daemon:
	cd daemon/cmd && go build -ldflags "-X main.version=$(VERSION)" -o ../../build/$(DAEMON_BIN) .

ui:
	cd ui/frontend && npm install && npm run build
	cd ui && go build -ldflags "-X main.version=$(VERSION)" -o ../build/$(UI_BIN) .

proto:
	protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/daemon.proto

ebpf:
	cd ebpf_prog && make

dev:
	cd ui && wails dev

clean:
	rm -rf build/
	rm -rf ui/frontend/dist
	rm -rf ui/frontend/node_modules

install: all
	install -Dm755 build/$(DAEMON_BIN) /usr/local/bin/$(DAEMON_BIN)
	install -Dm755 build/$(UI_BIN) /usr/local/bin/$(UI_BIN)
	install -Dm644 scripts/libresnitch-daemon.service /etc/systemd/system/libresnitch-daemon.service
	install -Dm644 scripts/libresnitch-ui.desktop /usr/share/applications/libresnitch-ui.desktop
	install -Dm644 assets/icon.svg /usr/share/icons/hicolor/scalable/apps/libresnitch.svg
	install -dm755 /etc/libresnitch/rules

uninstall:
	rm -f /usr/local/bin/$(DAEMON_BIN) /usr/local/bin/$(UI_BIN)
	rm -f /etc/systemd/system/libresnitch-daemon.service
	rm -f /usr/share/applications/libresnitch-ui.desktop
	rm -f /usr/share/icons/hicolor/scalable/apps/libresnitch.svg
	systemctl daemon-reload
