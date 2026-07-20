BINARY=email-manager
BUILD_DIR=./build

.PHONY: build run test install clean

build:
	go build -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) ./cmd/manager

run: build
	$(BUILD_DIR)/$(BINARY)

test:
	go test ./...

install: build
	sudo cp $(BUILD_DIR)/$(BINARY) /usr/local/bin/
	sudo cp systemd/email-manager.service /etc/systemd/system/
	sudo systemctl daemon-reload
	sudo systemctl enable email-manager

clean:
	rm -rf $(BUILD_DIR)
