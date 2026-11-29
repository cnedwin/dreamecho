# 本地开发与验证

DreamEcho 的开发入口运行在回环地址。Player 使用手机竖屏优先的网页，Studio 使用独立的作者会话。首次运行使用合成供应方和专用 PostgreSQL。

## 工具与依赖

[toolchain.json](../toolchain.json) 记录 Python 3.12.14、Node 24.22.1、pnpm 11.25.0、Go 1.25.7、TypeScript 5.9.3 和 PostgreSQL 17.11。Kotlin 架构检查还需要 JDK 21。从仓库根目录执行以下命令。Windows 虚拟环境解释器路径为 .venv/Scripts/python.exe。

~~~sh
python3 -m venv .venv
.venv/bin/python -m pip install --require-hashes -r requirements-d0.lock
pnpm install --frozen-lockfile --ignore-scripts
~~~

为架构检查准备锁定的解析器制品。将 DREAMECHO_KOTLIN_JAVA_HOME 指向 JDK 21 的安装目录。

~~~sh
export DREAMECHO_KOTLIN_CACHE="$PWD/work/kotlin-parser"
.venv/bin/python scripts/dreamecho_kotlin_bootstrap.py --cache "$DREAMECHO_KOTLIN_CACHE"
~~~

## 启动 Player 和 Studio

启动一个专用于 DreamEcho 的本地 PostgreSQL 17.11 实例。在终端设置 DREAMECHO_TEST_DATABASE_URL 为回环地址的管理连接，使用该实例的本地凭据。启动器会新建专用数据库和会话角色，并在退出时清理自己创建的实例内资源。

~~~sh
.venv/bin/python scripts/dreamecho_dev.py --allow-fresh-development-database --with-studio
~~~

默认 Player 在 http://127.0.0.1:8080，Studio 在 http://127.0.0.1:8081。以启动结果为准。加入 --verify-turn --verify-studio --smoke-seconds 1 可以执行一次有界的合成回合与作者修订验证。

## 检查

PR 按变更文件选择应用、服务和工具测试，只有存储相关改动才启动测试数据库。
本地可以用同一个入口预览或执行包含未提交文件的范围。

~~~sh
.venv/bin/python scripts/dreamecho_pr_check.py --base HEAD --worktree --plan
.venv/bin/python scripts/dreamecho_pr_check.py --base HEAD --worktree --run
~~~

Core 的 PostgreSQL 改动选择对应适配器或事务管理包。Operations 适配器使用
相关集成文件或显式关联的用例。找不到关联时，选路会指出需要补齐用例的文件。
直接改动独立验收用例时，PR 使用其集成标签编译测试。只有选中持久化验证时，
才需要配置本地回环 PostgreSQL。Android 应用的打包改动运行应用的 Debug 构建。

发布或跨模块关键链路变更时，可以通过 GitHub 的 **DreamEcho engineering gates**
手动运行完整验证。本地可使用同一个合并入口，从一次执行分别生成 D0 和 D1 报告。
D1 前置检查失败时，D0 仍按自己的条件运行 PostgreSQL 存储检查。

~~~sh
.venv/bin/python scripts/dreamecho_d1_check.py --with-d0
~~~

以下入口也可单独运行各项检查。

~~~sh
pnpm typecheck
pnpm test
.venv/bin/python scripts/dreamecho_generate.py
.venv/bin/python scripts/dreamecho_selfcheck.py
.venv/bin/python scripts/dreamecho_d1_check.py
~~~

生成检查默认比较构建产物。D0 和 D1 使用独立测试库，保留原始检查输出。仅静态检查时使用 --static-only，报告会保留数据库未运行状态。D1 的组件证据与产品场景验收分别记录。

D1 对本地 Core 集成矩阵要求零跳过，并编译全部 `integration` 测试。需要授权、预备会话或浏览器的实地验收保留 `-tags=integration` 的独立入口，运行前须满足各场景的配置和授权。

图像浏览器场景需要先构建对应的 Player 或 Studio，再通过独立 Core 运行器启动指定用例。例如，以下命令启动连接 Studio 的合成图像场景，并等待浏览器完成交互。用例以回环地址提供临时会话，只有完成该场景的浏览器操作和数据库断言后才算通过。

~~~sh
GOFLAGS='-run=^TestImageVideoConnectedStudioBrowserActualPostgres$' \
  .venv/bin/python scripts/dreamecho_core_check.py --allow-disposable-database
~~~

更多信息见[编码规范](engineering/coding-standards.md)、[项目结构](engineering/project-structure.md)和[当前设计基线](architecture/public-baseline.md)。
