# Skill Hub

Store and sync development-focused Agent Skills.

## Quick Start

```bash
# Sync skills (validates and copies automatically)
cd sync-tool && go run main.go
```

## Sync Tool

The sync tool automatically:
- **Validates** all skills in the `skills/` directory (invalid skills are skipped)
- **Syncs** valid skills to opencode and codex directories
- **Cleans up** removed skills from destinations

Sync locations:
- `~/.config/opencode/skill`
- `~/.codex/skills`

## Structure

- `skills/` - Skills (Agent Skills format)
- `sync-tool/` - Automatic sync and validation tool
