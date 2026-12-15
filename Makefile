# The sim is the wowsims/forever submodule at third_party/forever. Its Go protos are generated, not committed.
SIM := third_party/forever

.PHONY: setup sim-protos sim-data ui dev build build-windows package test addon-zip addon-test

setup: sim-protos sim-data
	cd frontend && npm install

# The files the app reads from the sim's repo at run time: the talent trees and the SIML specs. Go cannot embed files
# from another module, so they are copied under internal/simdata and committed; rerun after moving the submodule.
sim-data:
	mkdir -p internal/simdata/files/trees
	cp $(SIM)/ui/sim/talents/trees/*.json internal/simdata/files/trees/
	cd $(SIM)/ui && find specs -name '*.siml' | while read f; do mkdir -p ../../../internal/simdata/files/$$(dirname $$f) && cp $$f ../../../internal/simdata/files/$$f; done
	git -C $(SIM) rev-parse HEAD > internal/simdata/files/SIM_COMMIT

sim-protos: $(SIM)/sim/core/proto/api.pb.go

$(SIM)/sim/core/proto/api.pb.go: $(SIM)/proto/*.proto
	protoc -I=$(SIM)/proto \
		--go_opt=Mgoogle/protobuf/descriptor.proto=google.golang.org/protobuf/types/descriptorpb \
		--go_out=$(SIM)/sim/core $(SIM)/proto/*.proto

# The browser dev server: the app's API over HTTP, for working on the UI without a native window.
dev: sim-protos ui
	go run -tags with_db ./cmd/devserver

# The Wails CLI's package loader fails on Go 1.27 ("package embed without types"), so the app is built with go build
# and the tags `wails build` would add. The UI is built first: main.go embeds frontend/dist.
ui:
	cd frontend && npm run build

build: sim-protos ui
	go build -tags with_db,desktop,production -ldflags "-s -w" -o build/bin/WoWSims .

build-windows: sim-protos ui
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags with_db,desktop,production -ldflags "-H windowsgui -s -w" -o build/bin/WoWSims.exe .

# What a release ships for one system: make package OS=windows|macos|linux VERSION=0.4.0 (macOS on a Mac, Linux with
# the GTK and WebKitGTK 4.1 headers). The release workflow runs the same script.
package: sim-protos ui
	tools/package/package.sh $(OS) $(VERSION)

test: sim-protos
	go test -tags with_db ./internal/...

addon-zip:
	mkdir -p build/bin && cd addon && zip -qr ../build/bin/WoWSimsLink.zip WoWSimsLink

# The addon's offline harness (Lua 5.3 through fengari; the game runs 5.1).
addon-test:
	cd addon/test && npm install --no-audit --no-fund --silent && node run.js
