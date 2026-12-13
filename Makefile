PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
SKILLS_DIR ?= $(HOME)/.agents/skills
SKILL_DIR := $(DESTDIR)$(SKILLS_DIR)/design-data-flow

.PHONY: assets build test typecheck check install install-cli install-skill

assets:
	go generate ./web

build: assets
	go build -buildvcs=false -o dtp ./cmd/dtp

test: assets
	go test ./...

typecheck:
	npm run typecheck

check: typecheck test

install: install-cli install-skill

install-cli: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 0755 dtp "$(DESTDIR)$(BINDIR)/dtp"

install-skill:
	install -d "$(SKILL_DIR)/schema" "$(SKILL_DIR)/examples"
	install -m 0644 schema/pipeline.schema.json "$(SKILL_DIR)/schema/"
	install -m 0644 examples/create-user.json "$(SKILL_DIR)/examples/"
	sed 's|(skills/design-data-flow/SKILL.md)|(SKILL.md)|g' README.md > "$(SKILL_DIR)/README.md"
	sed 's|(../../schema/|(schema/|g; s|(../../README.md)|(README.md)|g' skills/design-data-flow/SKILL.md > "$(SKILL_DIR)/SKILL.md"
