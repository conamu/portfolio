# Docker images are built for linux/amd64 (GOARCH=amd64) and deployed to a linux/amd64 target.
IMAGE ?= ghcr.io/conamu/portfolio
TAG   ?= latest

.PHONY: build push deploy verify cv

# Refresh the embedded CV snapshot (data/cv.json) from the public rxresume
# API. Run when the resume changes; commit the result.
cv:
	./scripts/refresh-cv.sh

build:
	docker buildx build --platform linux/amd64 -t $(IMAGE):$(TAG) .

push: build
	docker push $(IMAGE):$(TAG)

deploy:
	kubectl apply -f k8s/portfolio.yaml
	kubectl apply -f k8s/public-route.yaml
	kubectl -n portfolio rollout status deploy/portfolio

verify:
	curl -fsS -o /dev/null -w '%{http_code}\n' https://conamu.com/
