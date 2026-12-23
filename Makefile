# ffos frpc 应用构建入口。
# 目标：fetch-frpc/build/test/pack/clean 与 linux amd64/arm64 隔离构建/打包。
APP_ID := com.ffos.frpc
FRP_VERSION := 0.71.1
GO ?= go
GOARCH ?= $(shell $(GO) env GOARCH)
GOOS ?= linux
FRP_DIR := third_party/frp/v$(FRP_VERSION)/linux-$(GOARCH)

.PHONY: build test pack clean fetch-frpc build-linux-amd64 build-linux-arm64 \
	pack-linux-amd64 pack-linux-arm64

# 下载并校验官方 frpc/frps（两个架构），产物在 third_party/frp/ 下。
fetch-frpc:
	./scripts/fetch-frpc.sh $(FRP_VERSION) amd64
	./scripts/fetch-frpc.sh $(FRP_VERSION) arm64

# 本机构建：生成 bin/server 与 bin/frpc，供 ffos-app dev / make pack 使用。
build:
	mkdir -p bin
	@if [ ! -x "$(FRP_DIR)/frpc" ]; then echo "缺少 $(FRP_DIR)/frpc，请先执行 make fetch-frpc" >&2; exit 1; fi
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/server ./server
	cp "$(FRP_DIR)/frpc" bin/frpc
	chmod 0755 bin/frpc

# 单元测试 + 可选前端脚本测试；存在真实 frpc/frps 时启用集成测试。
test:
	@FRPC_BIN="third_party/frp/v$(FRP_VERSION)/linux-$(GOARCH)/frpc"; \
	FRPS_BIN="third_party/frp/v$(FRP_VERSION)/linux-$(GOARCH)/frps"; \
	if [ -x "$$FRPC_BIN" ] && [ -x "$$FRPS_BIN" ]; then \
		echo "启用真实 frpc 集成测试：$$FRPC_BIN"; \
		FRPC_TEST_BIN="$$FRPC_BIN" FRPS_TEST_BIN="$$FRPS_BIN" CGO_ENABLED=0 $(GO) test ./...; \
	else \
		CGO_ENABLED=0 $(GO) test ./...; \
	fi
	@if command -v node >/dev/null 2>&1 && [ -f ui/app_test.mjs ]; then node --test ui/app_test.mjs; else echo "跳过前端测试（node 或 ui/app_test.mjs 不存在）"; fi

pack: build
	mkdir -p dist
	./scripts/pack-app.sh . dist/$(APP_ID).opkg

clean:
	rm -rf bin dist build

# 隔离目录交叉构建，不覆盖本机 bin/。
build-linux-amd64:
	$(MAKE) build-arch ARCH=amd64

build-linux-arm64:
	$(MAKE) build-arch ARCH=arm64

.PHONY: build-arch
build-arch:
	mkdir -p build/linux-$(ARCH)
	@if [ ! -x "third_party/frp/v$(FRP_VERSION)/linux-$(ARCH)/frpc" ]; then echo "缺少 third_party/frp/v$(FRP_VERSION)/linux-$(ARCH)/frpc，请先执行 make fetch-frpc" >&2; exit 1; fi
	CGO_ENABLED=0 GOOS=linux GOARCH=$(ARCH) $(GO) build -trimpath -o build/linux-$(ARCH)/server ./server
	cp "third_party/frp/v$(FRP_VERSION)/linux-$(ARCH)/frpc" build/linux-$(ARCH)/frpc
	chmod 0755 build/linux-$(ARCH)/frpc

pack-linux-amd64: build-linux-amd64
	mkdir -p dist
	./scripts/pack-arch.sh amd64 dist/$(APP_ID)-linux-amd64.opkg

pack-linux-arm64: build-linux-arm64
	mkdir -p dist
	./scripts/pack-arch.sh arm64 dist/$(APP_ID)-linux-arm64.opkg
