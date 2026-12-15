# ARTEX 随附的 ffuf 字典

小而精、离线优先的字典，让 `ffuf` 在任何部署方式（Docker 镜像、发布 zip、本地检出）下
开箱即用，不需要在运行时下载 SecLists。

| 文件 | 用途 | 镜像内路径 | 检出内路径 |
|---|---|---|---|
| `common.txt` | Web 内容发现（`/FUZZ`） | `/opt/wordlists/common.txt` | `./wordlists/common.txt` |
| `api.txt` | API 路径段（`/api/FUZZ`） | `/opt/wordlists/api.txt` | `./wordlists/api.txt` |
| `subdomains.txt` | vhost 模糊测试（`Host: FUZZ.target`） | `/opt/wordlists/subdomains.txt` | `./wordlists/subdomains.txt` |
| `params.txt` | 参数名（`?FUZZ=test`） | `/opt/wordlists/params.txt` | `./wordlists/params.txt` |

`WORDLISTS_DIR` / `FFUF_WORDLISTS_DIR` 指向镜像里的 `/opt/wordlists`。
本地运行（不用 Docker）时，同样的文件位于 `./wordlists/`。

## 镜像占用与许可证

随附的 4 份字典由 ARTEX 自行维护（不是再分发的第三方文件），采用 **AGPL-3.0** 许可
（与 ARTEX 相同）：

| 文件 | 条目数 | 大小（字节） | 许可证 | 来源 |
|---|---:|---:|---|---|
| `common.txt` | 391 | 3,091 | AGPL-3.0 | ARTEX 自行维护 |
| `api.txt` | 964 | 10,121 | AGPL-3.0 | ARTEX 自行维护 |
| `subdomains.txt` | 453 | 3,160 | AGPL-3.0 | ARTEX 自行维护 |
| `params.txt` | 949 | 9,641 | AGPL-3.0 | ARTEX 自行维护 |
| **字典小计** | **2,757** | **26,013** | | |

字典文件只有条目，没有注释头：ffuf 会把每一行——包括 `#` 开头的行——都当成要尝试的词。

`Dockerfile`（`COPY wordlists/ /opt/wordlists/`）还会复制 `fetch-seclists.sh`
（约 17 KB，AGPL-3.0）和本 `README.md`（约 7 KB，AGPL-3.0）；`.dockerignore`
排除了 `.cache/`、`upstream/` 与 `seclists/`。加进 Docker 镜像的总量约 **50 KB**
（其中字典 26,013 字节）。

### 按需获取的上游许可证（`fetch-seclists.sh`）

上游社区字典一份都没有随仓库、发布 zip 或 Docker 镜像捆绑；`fetch-seclists.sh` 按需把
它们下载到被 git 忽略、也被 `.dockerignore` 排除的临时空间里：

| 上游 | 许可证 |
|---|---|
| `danielmiessler/SecLists` | MIT |
| `chrislockard/api_wordlist` | MIT |
| `n0kovo/n0kovo_subdomains` | GPL-3.0 |
| Assetnote（`wordlists-cdn.assetnote.io`） | Apache-2.0（`commonspeak2-wordlists` / Assetnote 公开字典） |
| `six2dez/OneListForAll` | 上游没有许可证文件 |
| `jhaddix` gists | 上游没有许可证头 |

## 快速用法

```bash
# 1. content discovery (fast default: first 200 lines for a deadline-safe pass)
head -n 200 /opt/wordlists/common.txt > /tmp/common-fast.txt
ffuf -u https://target/FUZZ -w /tmp/common-fast.txt \
  -mc 200,301,302,307,308,401,403 -fc 404 \
  -rate 50 -t 20 -of json -o ffuf.json

# 2. full curated run
ffuf -u https://target/FUZZ -w /opt/wordlists/common.txt \
  -mc 200,301,302,307,308,401,403 \
  -rate 50 -t 20 -of json -o ffuf.json

# 3. API surface
ffuf -u https://target/api/FUZZ -w /opt/wordlists/api.txt \
  -mc 200,201,301,302,401,403 -e .json \
  -rate 50 -t 20 -of json -o ffuf-api.json

# 4. vhost / subdomain
ffuf -u http://target -H "Host: FUZZ.target" -w /opt/wordlists/subdomains.txt \
  -mc 200,301,302 -rate 50 -t 20 -of json -o ffuf-vhost.json

# 5. parameter discovery
ffuf -u "https://target/page?FUZZ=test" -w /opt/wordlists/params.txt \
  -mc 200 -rate 50 -t 20 -of json -o ffuf-param.json
```

始终用 `ingest_scan_output`（`ffuf-json`）来摄取结果，而不是粘贴原始输出，并遵守任务的
噪声档位（`-rate`/`-t` 参数取自提示词）。

## 按需获取社区分层（`fetch-seclists.sh`）

随附的文件刻意很小。更大的项目可以拉取社区字典集——SecLists、Assetnote、Jhaddix
gists、OneListForAll、n0kovo、chrislockard/api_wordlist——按桶合并，并做一次保序的
**去重检查**：

```bash
./wordlists/fetch-seclists.sh --list    # inventory with sizes, no download
./wordlists/fetch-seclists.sh --check   # HEAD-check every URL, no download
./wordlists/fetch-seclists.sh --small   # fast tier, default (<1 MB)
./wordlists/fetch-seclists.sh --medium  # standard engagement tier (~55 MB)
./wordlists/fetch-seclists.sh --full    # deep tier (~400 MB: best-dns, 2m-subs, OLFA short, dir-list-big)
```

| 分层 | 内容 | API | DNS | 参数 |
|---|---|---|---|---|
| `--small` | seclists common + raft-small-dirs | seclists api-endpoints + api-seen-in-wild + mazen160 + apilist (objects/actions/paths/seen-in-wild) | seclists top-5k | burp-parameter-names |
| `--medium` | + raft-large-dirs/files, OLFA micro, Jhaddix content_discovery | + assetnote apiroutes（带日期的文件） | + top-20k, n0kovo-small, Jhaddix all | + assetnote parameters（带日期的文件） |
| `--full` | + dir-list-2.3-medium/big, OLFA short | — | + n0kovo medium/large/huge, best-dns 10M, 2m-subs, assetnote subdomains（带日期的文件） | — |

输出（临时空间，被 git 忽略，由脚本重新生成，绝不提交）：

- `wordlists/.cache/<tier>/<bucket>/*.txt` —— 原始下载
- `wordlists/upstream/<bucket>.txt` —— 合并后的、可直接给 ffuf 用的集合
  （`content/api/dns/params.txt`）
- `wordlists/upstream/MANIFEST.txt` —— 分层、日期、固定的修订版本、每个来源的 URL 与
  sha256，以及每个桶的 输入/去重后/移除重复 计数

### 固定的来源

每个分层的每个来源都会对照脚本里保存的 sha256 校验；没有固定哈希的来源会被拒绝。因此
一次运行要么产出相同的字节，要么以 `checksum mismatch` 失败；上游数据绝不会悄悄变化。

- GitHub 来源（SecLists、OneListForAll、n0kovo、chrislockard）固定到某个提交。
- 两个 Jhaddix gist 固定到某个 gist 修订版本。
- Assetnote 的 `automated` 源固定到带日期的 CDN 文件（`2026_08_27`）。
- Assetnote 的两个 `manual` 文件（`best-dns-wordlist.txt`、`2m-subdomains.txt`）在上游
  没有版本。如果上游替换了其中一个，运行会在它的校验和上失败，而不是使用新内容；
  其他来源不受影响。

要换到更新的上游数据，请在脚本里同时修改修订版本或文件及其哈希（下载文件后运行
`sha256sum`）。如果某个被固定的文件从上游消失，运行会失败并说明是哪一个。

所有结果先在暂存目录里构建，只有每次下载、校验与合并都成功之后才移入
`wordlists/upstream/`。失败的运行会保留此前的集合与 `MANIFEST.txt` 不动，所以两者
总是匹配的。

```bash
ffuf -u https://target/FUZZ -w wordlists/upstream/content.txt -mc 200,301,302,401,403 -of json -o ffuf.json
```

### 去重与大小写策略（为什么合并在 ffuf 看来仍然正确）

- **去重，精确匹配，区分大小写**：`Admin`、`ADMIN` 与 `admin`
  是三个不同的条目，全部保留——目标是
  区分大小写的（`/Admin` 与 `/admin` 可能是不同的资源），
  所以合并**绝不转小写、绝不做大小写折叠，任何桶都不做**。
- **首次出现者胜出，顺序保留**：按频率排序的来源
  （raft、assetnote、n0kovo）保持自己的排名，所以命中会出现得早；
  后来的来源只填补空缺（它们的重复项会被报告，不会被添加）。
- 规范化仅限于去掉 CRLF、修剪空白、删除
  空行与 `#` 注释。每次运行都会打印每个桶的
  `in / unique / dupes-removed (%)`，外加一份 MANIFEST 供审计。
