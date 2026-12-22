#!/bin/sh
set -o errexit
set -o nounset


LD_FLAGS='-s -w'
PACK=true
SIGN=false
if [ "$(uname)" = "Darwin" ]; then
    LD_FLAGS='-s -w -extldflags=-Wl,-no_warn_duplicate_libraries'
    PACK=false
    SIGN=true
fi

resign() {
    if [ "$SIGN" = true ]; then
        codesign --force --sign - "$1"
    fi
}

# must stop blue extension in vscode, restart extensions, and then installing the new binary should work
# go install golang.org/x/vuln/cmd/govulncheck@latest
./scripts/fetch-wgpu-libs.sh && cd editors/code && npm i && yes | npx @vscode/vsce package --allow-missing-repository && codium --install-extension blue-vscode-*.vsix && rscode --install-extension blue-vscode-*.vsix && cd ../.. && go env -w CGO_ENABLED=1 && govulncheck ./... && go vet ./... && golangci-lint run --timeout=5m && go clean -testcache && go test -tags="rgfw" -race ./... && rm -f blue && go build -tags="rgfw" -ldflags="$LD_FLAGS" && strip blue && resign blue && if [ "$PACK" = true ]; then upx blue; fi && mkdir -p ~/.local/blue/bin && cp blue ~/.local/blue/bin/.blue.new && mv -f ~/.local/blue/bin/.blue.new ~/.local/blue/bin/blue && ./gen-man.sh && sudo mkdir -p /usr/local/man/man1 && sudo cp man/blue.1 /usr/local/man/man1
