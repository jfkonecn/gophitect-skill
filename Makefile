PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
SKILLS_DIR ?= $(HOME)/.agents/skills
CLAUDE_SKILLS_DIR ?= $(HOME)/.claude/skills

.PHONY: assets build test typecheck check install install-cli install-skill install-codex install-claude \
        install-codex-skill install-claude-skill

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
install-codex: install-cli install-codex-skill
install-claude: install-cli install-claude-skill
install-skill: install-codex-skill install-claude-skill

install-cli: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 0755 dtp "$(DESTDIR)$(BINDIR)/dtp"

install-codex-skill: SKILL_DIR := $(DESTDIR)$(SKILLS_DIR)/data-transport-phenomena
install-claude-skill: SKILL_DIR := $(DESTDIR)$(CLAUDE_SKILLS_DIR)/data-transport-phenomena
install-codex-skill install-claude-skill:
	install -d "$(SKILL_DIR)/schema" "$(SKILL_DIR)/examples/plans"
	install -m 0644 schema/pipeline.schema.json "$(SKILL_DIR)/schema/"
	install -m 0644 examples/plans/*.json "$(SKILL_DIR)/examples/plans/"
	install -m 0644 examples/create-user.json "$(SKILL_DIR)/examples/"
	sed 's|(skills/data-transport-phenomena/SKILL.md)|(SKILL.md)|g' README.md > "$(SKILL_DIR)/README.md"
	sed 's|(../../schema/|(schema/|g; s|(../../README.md)|(README.md)|g' skills/data-transport-phenomena/SKILL.md > "$(SKILL_DIR)/SKILL.md"
