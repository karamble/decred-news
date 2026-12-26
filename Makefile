DEPLOY_HOST ?= mapaho
DEPLOY_DIR  ?= /root/decred-news

.PHONY: harvest publish

# Collect a month's public record: make harvest MONTH=2026-12
harvest:
	go run ./tools/harvest -from $(MONTH)

# Copy the issues and their images to mapaho, where decredcommunity.org
# reads them (mounted read-only into the site's container, picked up within
# a minute; no site rebuild).
publish:
	ssh $(DEPLOY_HOST) "mkdir -p $(DEPLOY_DIR)"
	rsync -az --delete --chmod=D755,F644 journal img $(DEPLOY_HOST):$(DEPLOY_DIR)/
