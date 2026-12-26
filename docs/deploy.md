# Deploy

这份指南将从零开始部署本项目。

在部署过程中，我们将使用 Makefile 中的命令来启动依赖的环境（包括 MySQL、etcd、Redis 等数据库和缓存服务），然后编译并运行特定的服务。

如果对具体的构建和启动流程感兴趣，请查阅 [Build](./build.md) 页面。

## 先决条件

需要安装的软件包：

- Docker
  - 请参考 [Docker 官方文档](https://docs.docker.com/get-docker/) 安装 Docker。
  - 用于启动 MySQL、etcd、Redis 等服务。
- tmux (Windows 下可用 `psmux` 替代)
  - 便于在终端中管理多个会话，提高运维效率。
  - Makefile 中的命令会默认在 tmux 中执行。

- Make
  - 用于执行 Makefile 中定义的各种命令，如启动服务、编译项目等。

## 本地部署

### 启动环境

#### 清理本地环境（可选）

```shell
make clean-all
```

#### 修改配置文件

复制示例配置生成 `config/config.yaml`：

```shell
cp config/config.example.yaml config/config.yaml
```

修改必要配置：

```yaml
server:
  # 鉴权用的 ed25519 私钥
  # openssl genpkey -algorithm ed25519
  private-key: | # PKCS#8
    -----BEGIN PRIVATE KEY-----
    <替换为自己生成的密钥>
    -----END PRIVATE KEY-----

# 用于拉取公共信息的教务处账号
defaultUser:
  account: '<教务处学号>'
  password: '<教务处密码>'
```

#### 启动环境基础容器（数据库等）

```shell
make env-up
# make env-down  停止环境基础容器
```

### 启动服务

```shell
make <target>  启动特定服务
make api course ... 支持启动多个服务
make all  启动所有服务
make kill  杀死所有服务
```

`<target>` 为服务名称，即 `cmd` 目录下的文件夹名称。

### 在 Apifox 中调试接口

1. 切换环境：加入 Apifox 项目后，将环境切换为「开发环境」，即可开始本地调试
2. 获取登录态：先调用 `内部用 / 登录` 接口登录个人账号，再调用 `鉴权 / 获取 Token` 接口获取访问令牌
3. 调试业务接口：完成鉴权后，即可直接调试课表、学业等业务接口
4. 凭证过期处理：若调试过程中遇到 `cookie` 过期，重新调用一次 `内部用 / 登录` 接口即可自动刷新环境变量

> [!NOTE]
> 登录与鉴权接口已配置自动提取脚本，`cookie`、`id` 和 `token` 会自动注入环境变量，无需手动复制

## 服务器部署

> [!NOTE]
> 此部分供 west2-online 成员参考

### 常规部署

日常部署直接在 [GitHub Actions](https://github.com/west2-online/fzuhelper-server/actions/workflows/deploy.yaml) 手动触发 `Deploy to Cloud Server` 工作流，勾选需要发布的服务即可。

工作流会自动并行构建对应服务的 Docker 镜像，推送到阿里云容器镜像仓库（ACR），然后 SSH 登录云服务器执行 `/home/srv/hack/docker-run.sh <target>` 拉取最新镜像并重启容器，不需要在本地手动推送镜像。

### 新服务器初始化

首次部署或新增服务器节点时，需先在服务器上安装并启动 Docker（以及 `jq`，供 `image-refresh.sh` 使用），再完成以下配置。

#### 登录阿里云容器镜像服务

在服务器上登录阿里云容器镜像仓库，以便拉取镜像：

```shell
docker login --username=west2gold@aliyun.com registry.cn-hangzhou.aliyuncs.com
```

密码请参阅 [飞书文档](https://west2-online.feishu.cn/wiki/Bnvhw9adGizcOFk5jRccOWnbn1g)（需要登录飞书账号且具备一定权限）。

#### 拷贝相关文件

我们区分了核心节点和业务节点，这是基于分布式的设计。

> 实际上并不是完全的分布式，毕竟是学校项目，我们没有企业那么多服务器，所以我们简单分为了核心节点和业务节点。
>
> - 核心节点：服务器配置高，储存配置，作为持久化存储、消息队列、缓存应用程序的节点。
> - 业务节点：服务器配置低，实现业务功能的节点，这样满足了可以随时扩缩容的需求。
>
> 这样的设计，在经费不足的时候也可以统一一个节点，适配性较高。

将所需文件同步到云服务器的工作目录（工作流默认使用 `/home/srv/`）：

- 核心节点：
  - `./docker/docker-compose.yml`：MySQL、Redis、etcd 等基础环境搭建
  - `./docker/script/etcd-monitor.sh`：etcd 持续监听配置及热更新（无需手动调用）
  - `./docker/env/`：基础环境的 env 文件
  - `./config/config.yaml`、`./config/sql/init.sql`：配置文件与初始化 SQL
- 业务节点：
  - `./hack/image-refresh.sh`：比对 ACR 镜像并拉取新版本
  - `./hack/docker-run.sh`：拉取最新镜像并重启对应容器

可以使用 `rsync` 上传，完成后目录结构类似如下：

```shell
.
├── docker
│   ├── script
│   │   └── etcd-monitor.sh
│   ├── env
│   │   ├── redis.env
│   │   ├── mysql.env
│   │   └── etcd.env
│   └── docker-compose.yml
├── config
│   ├── sql
│   │   └── init.sql
│   └── config.yaml
└── hack
    ├── image-refresh.sh
    └── docker-run.sh
```

在核心节点执行 `docker compose -f ./docker/docker-compose.yml up -d` 启动基础环境后，业务服务即可通过 GitHub Actions 部署。

#### 手动重启容器（备用）

如果需要跳过工作流直接在服务器上重启服务，可在 `/home/srv/hack` 目录下执行：

```shell
bash ./docker-run.sh <target>
```

脚本会先拉取最新镜像，再重建并启动对应容器。
