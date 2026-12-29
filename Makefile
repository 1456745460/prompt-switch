BUILD = .build
GO ?= $(if $(wildcard $(BUILD)/go/bin/go),$(BUILD)/go/bin/go,go)
SDK ?= $(shell xcode-select -p)/SDKs/MacOSX.sdk
APP = Prompt Switch.app/Contents
VERSION := $(shell /usr/libexec/PlistBuddy -c "Print :CFBundleShortVersionString" Info.plist)
ARCH ?= $(shell uname -m)
MACZIP := downloads/Prompt-Switch-$(VERSION)-macOS-$(ARCH).zip
WINZIP := downloads/Prompt-Switch-$(VERSION)-Windows-x64.zip
FLAGS = -trimpath -tags production,purego

.PHONY: test app windows dist
test:
	CGO_ENABLED=0 $(GO) test -tags purego ./Sources

app:
	@mkdir -p "$(APP)/MacOS" "$(APP)/Resources" $(BUILD)/AppIcon.iconset
	CGO_ENABLED=0 $(GO) build $(FLAGS) -ldflags="-s -w" -o "$(APP)/MacOS/PromptSwitch" ./Sources
	cp Info.plist "$(APP)/Info.plist"
	xcrun swift -sdk $(SDK) Tools/Icon.swift
	iconutil -c icns $(BUILD)/AppIcon.iconset -o "$(APP)/Resources/AppIcon.icns"
	codesign --force --sign - "Prompt Switch.app"

windows:
	@mkdir -p $(BUILD)
	$(GO) run github.com/tc-hib/go-winres@v0.3.3 simply --manifest gui --icon Tools/App.ico --arch amd64 --out Sources/rsrc --product-name "Prompt Switch" --product-version $(VERSION).0.0
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(FLAGS) -ldflags="-s -w -H windowsgui" -o $(BUILD)/PromptSwitch.exe ./Sources

dist: app windows
	@mkdir -p downloads
	rm -f "$(MACZIP)" "$(WINZIP)"
	zip -r -y -q "$(MACZIP)" "Prompt Switch.app" -x "*.DS_Store"
	zip -j -q "$(WINZIP)" $(BUILD)/PromptSwitch.exe
	shasum -a 256 "$(MACZIP)" "$(WINZIP)"
