.PHONY: web web-open desktop desktop-run dmg cli test vet
web:          ; scripts/run-web.sh
web-open:     ; scripts/run-web.sh --open
desktop:      ; scripts/build-desktop.sh --dev
desktop-run:  ; scripts/run-desktop.sh
dmg:          ; scripts/build-desktop.sh --dmg
cli:          ; scripts/install-cli.sh
test:         ; go test ./...
vet:          ; go vet ./...
