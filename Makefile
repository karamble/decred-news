DEPLOY_HOST ?= mapaho
DEPLOY_DIR  ?= /root/decred-news

.PHONY: harvest videos transcripts publish

# Collect a month's public record: make harvest MONTH=2026-12
harvest:
	go run ./tools/harvest -from $(MONTH)

# Add only the YouTube uploads, and their transcripts, to data files that
# exist already (nothing else in them changes): make videos FROM=2024-01 TO=2026-11
videos:
	go run ./tools/harvest -videos-only -from $(FROM) -to $(TO)

# Fetch only the transcripts still missing for the uploads in the data
# files: make transcripts FROM=2024-01 TO=2026-11
transcripts:
	go run ./tools/harvest -retry-transcripts -from $(FROM) -to $(TO)

# Copy the issues and their images to mapaho, where decredcommunity.org
# reads them (mounted read-only into the site's container, picked up within
# a minute; no site rebuild).
publish:
	ssh $(DEPLOY_HOST) "mkdir -p $(DEPLOY_DIR)"
	rsync -az --delete --chmod=D755,F644 journal img $(DEPLOY_HOST):$(DEPLOY_DIR)/
