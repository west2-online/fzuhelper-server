# 辅助工具安装列表
# 执行 go install github.com/cloudwego/hertz/cmd/hz@latest
# 执行 go install github.com/cloudwego/kitex/tool/cmd/kitex@latest
# 执行 go install golang.org/x/tools/cmd/goimports@latest
# 执行 go install golang.org/x/vuln/cmd/govulncheck@latest
# 执行 go install mvdan.cc/gofumpt@latest
# 访问 https://golangci-lint.run/welcome/install/ 以查看安装 golangci-lint 的方法



# 默认输出帮助信息
.DEFAULT_GOAL := help
GIT_ROOT := $(if $(findstring ;,$(PATH)),$(strip $(shell git --exec-path)))
ifneq ($(GIT_ROOT),)
GIT_ROOT := $(GIT_ROOT)/../../..
SHELL := $(GIT_ROOT)/bin/bash.exe
export PATH := $(GIT_ROOT)/bin;$(GIT_ROOT)/usr/bin;$(PATH)$(if $(LOCALAPPDATA),;$(subst \,/,$(LOCALAPPDATA))/Microsoft/WinGet/Links)
endif
# 远程仓库
REMOTE_REPOSITORY = registry.cn-hangzhou.aliyuncs.com/west2-online/fzuhelper-server
# 项目 MODULE 名
MODULE = github.com/west2-online/fzuhelper-server
# 当前架构
ARCH = $(shell uname -m)
# 目录相关
DIR = $(CURDIR)
CMD = $(DIR)/cmd
CONFIG_PATH = $(DIR)/config
IDL_PATH = $(DIR)/idl
OUTPUT_PATH = $(DIR)/output
API_PATH= $(DIR)/cmd/api
IMAGE_TAR_DIR = $(OUTPUT_PATH)/images

# 服务名
SERVICES := api user classroom course launch_screen paper academic version common oa captcha

PREFIX = [Makefile]

.PHONY: help
help:
	@echo "Available targets:"
	@echo "  {service name}    : Build a specific service (e.g., make api). use BUILD_ONLY=1 to avoid auto bootstrap."
	@echo "                      Available service list: [${SERVICES}]"
	@echo "  all               : Build and start all services in tmux (use BUILD_ONLY=1 to build only)."
	@echo "  kill              : Kill the tmux session used by local services."
	@echo "  env-up            : Start the docker-compose environment."
	@echo "  env-down          : Stop the docker-compose environment."
	@echo "  kitex-gen-%       : Generate Kitex service code for a specific service (e.g., make kitex-gen-user)."
	@echo "  kitex-update-%    : Update Kitex generated code for a specific service (e.g., make kitex-update-user)."
	@echo "  hertz-gen-api     : Generate Hertz scaffold based on the API IDL."
	@echo "  test              : Run unit tests for the project."
	@echo "  clean             : Remove the 'output' directories and related binaries."
	@echo "  clean-all         : Stop docker-compose services if running and remove 'output' directories and docker data."
	@echo "  push-%            : Build and push a specific service to the remote repository (e.g., make push-api)."
	@echo "  build-image-%     : Build a specific service image only (e.g., make build-image-api)."
	@echo "  push-image-%      : Push an already built image to the remote repository (e.g., make push-image-api)."
	@echo "  save-image-%      : Export a built image to a tar file (used between CI jobs)."
	@echo "  load-image-%      : Import a built image from a tar file (used between CI jobs)."
	@echo "  fmt               : Format the codebase using gofumpt."
	@echo "  import            : Optimize import order and structure."
	@echo "  vet               : Check for possible errors with go vet."
	@echo "  lint              : Run golangci-lint on the codebase."
	@echo "  verify            : Format, optimize imports, and run linters and vet on the codebase."
	@echo "  license           : Check and add license to go file and shell script."

## --------------------------------------
## 构建与调试
## --------------------------------------

# 安装/更新必要的辅助工具到 GOPATH，其中 golangci-lint 在遇到大版本更新（如抬升 go 版本）时需要手动更改版本号
.PHONY: refresh-tools
refresh-tools:
	go install github.com/cloudwego/hertz/cmd/hz@latest
	go install github.com/cloudwego/kitex/tool/cmd/kitex@latest
	go install golang.org/x/tools/cmd/goimports@latest
	go install golang.org/x/vuln/cmd/govulncheck@latest
	go install mvdan.cc/gofumpt@latest
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b "$$(go env GOPATH)/bin" v2.15.0

# 启动必要的环境，比如 etcd、mysql
COMPOSE = docker compose -f ./docker/docker-compose.dev.yml

.PHONY: env-up
env-up:
	@$(COMPOSE) up -d --wait

# 关闭开发环境，保留数据卷
.PHONY: env-down
env-down:
	@$(COMPOSE) down

# 生成基于 Kitex 的业务代码，在新建业务时使用
# TODO: 这么写是因为 kitex 这个 cli 太难用了，计划修改成 cwgo 的
.PHONY: kitex-gen-%
kitex-gen-%:
	mkdir -p $(CMD)/$* && cd $(CMD)/$* && \
	kitex \
	-gen-path ../../kitex_gen \
	-service "$*" \
	-module "$(MODULE)" \
	-type thrift \
	-thrift template=slim \
	$(DIR)/idl/$*.thrift
	go mod tidy

# 更新 kitex_gen 中的对应模块，不会影响 cmd 中的业务
.PHONY: kitex-update-%
kitex-update-%:
	kitex -module "${MODULE}" -thrift template=slim idl/$*.thrift

# 生成基于 Hertz 的脚手架
# TODO: 这个和 Kitex 的区别在于这个 update 实际上做了 gen 的工作，相关路径需要在 .hz 中修改
.PHONY: hertz-gen-api
hertz-gen-api:
	hz update -idl ${IDL_PATH}/api.thrift -t template=slim

# 单元测试
# -gcflags="all=-l -N": -l 表示禁用内联优化，-N 表示禁用优化
# -parallel=16: 可以并行运行的测试数量，这里设置为 16
# -p=16: 指定并行构建的最大数量，这里设置为 16
# -covermode=atomic: 设置覆模式为原子模式
# -race: 启用竞态检测，检查并发代码中的数据竞争问题 1.26.1 不支持竞态检测，详见：https://github.com/golang/go/issues/77597 官方计划在 1.26.2 中支持
# 我们通过`go list`来列出所有的包，然后通过`grep`来过滤掉不需要测试的包
TEST_FLAGS = -gcflags="all=-l -N" -coverprofile=coverage.txt -parallel=16 -p=16 -covermode=atomic -coverpkg=./...
ifdef CI
TEST_CMD = gotestsum --format github-actions --format-hide-empty-pkg --
else
TEST_CMD = go test
endif

.PHONY: test
test:
	$(TEST_CMD) $(TEST_FLAGS) \
		`go list ./... | grep -E -v "kitex_gen|.github|idl|docs|config|deploy|docker"`

# 本地服务默认在 tmux 中启动
GOALS_SERVICES := $(if $(filter all,$(MAKECMDGOALS)),$(SERVICES),$(filter $(SERVICES),$(MAKECMDGOALS)))
LAST_SERVICE := $(lastword $(GOALS_SERVICES))

.PHONY: all
all: $(SERVICES)

.PHONY: kill
kill:
	@bash ./hack/tmux.sh kill

.PHONY: $(SERVICES)
$(SERVICES):
	@echo "$(PREFIX) Building $@..." && bash ./docker/script/build.sh $@ && echo "$(PREFIX) Build $@ completed."
ifndef BUILD_ONLY
	@echo "$(PREFIX) Starting $@ in tmux..."
	@bash ./hack/tmux.sh start $@ $(if $(filter $@,$(LAST_SERVICE)),--attach,)
endif

# 构建指定服务的镜像，仅构建不推送
.PHONY: build-image-%
build-image-%:
	@if echo "$(SERVICES)" | grep -wq "$*"; then \
		arch="$(ARCH)"; \
		if [ "$$arch" = "x86_64" ] || [ "$$arch" = "amd64" ]; then \
			echo "Building $* for amd64 architecture..."; \
			docker build --build-arg SERVICE=$* --build-arg CI=$${CI} -t $(REMOTE_REPOSITORY):$* -f docker/Dockerfile .; \
		else \
			echo "Building $* using buildx for amd64 architecture..."; \
			docker buildx build --platform linux/amd64 --build-arg SERVICE=$* --build-arg CI=$${CI} -t $(REMOTE_REPOSITORY):$* -f docker/Dockerfile --load .; \
		fi; \
	else \
		echo "Service '$*' is not a valid service. Available: [$(SERVICES)]"; \
		exit 1; \
	fi

# 将构建好的镜像导出为 tar，供 CI 在 job 之间传递
.PHONY: save-image-%
save-image-%:
	@mkdir -p $(IMAGE_TAR_DIR)
	docker save -o $(IMAGE_TAR_DIR)/$*.tar $(REMOTE_REPOSITORY):$*

# 从 tar 中导入镜像
.PHONY: load-image-%
load-image-%:
	docker load -i $(IMAGE_TAR_DIR)/$*.tar

# 推送已经构建好的镜像到镜像服务中，仅推送不构建
.PHONY: push-image-%
push-image-%:
	docker push $(REMOTE_REPOSITORY):$*

# 推送到镜像服务中，需要提前 docker login，否则会推送失败
# 不设置同时推送全部服务，这是一个非常危险的操作
.PHONY: push-%
push-%:
	@read -p "Confirm service name to push (type '$*' to confirm): " CONFIRM_SERVICE; \
	if [ "$$CONFIRM_SERVICE" != "$*" ]; then \
		echo "Confirmation failed. Expected '$*', but got '$$CONFIRM_SERVICE'."; \
		exit 1; \
	fi
	@$(MAKE) --no-print-directory build-image-$*
	@$(MAKE) --no-print-directory push-image-$*
## --------------------------------------
## 清理与校验
## --------------------------------------

# 清除所有的构建产物
.PHONY: clean
clean:
	@find . -type d -name "output" -exec rm -rf {} + -print

# 清除所有构建产物、compose 环境和它的数据
.PHONY: clean-all
clean-all: clean
	@$(COMPOSE) down --volumes

# 格式化代码，我们使用 gofumpt，是 fmt 的严格超集
.PHONY: fmt
fmt:
	gofumpt -l -w .

# 优化 import 顺序结构
.PHONY: import
import:
	goimports -w -local github.com/west2-online .

# 检查可能的错误
.PHONY: vet
vet:
	go vet ./...

# 代码格式校验
.PHONY: lint
lint:
	golangci-lint run --config=./.golangci.yml --tests --allow-parallel-runners --show-stats --verbose

# 检查依赖漏洞
.PHONY: vulncheck
vulncheck:
	govulncheck ./...

# 一键修正规范并执行代码检查，同时运行 license 检查
.PHONY: verify
verify: license vet fmt import lint vulncheck

# 补齐 license
.PHONY: license
license:
	sh ./hack/add-license.sh
