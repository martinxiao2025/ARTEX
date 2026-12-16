# ARTEX 捆绑 ffuf 单词列表

小型、精心策划、离线优先的单词列表，因此 `ffuf` 在每个方面都可以开箱即用
无需下载即可部署（Docker 镜像、发布 zip、本地结帐）
运行时的 SecList。

|文件 |使用|图片路径|结账路径 |
|---|---|---|---|
| `common.txt` |网页内容发现 (`/FUZZ`) | `/opt/wordlists/common.txt` | `./wordlists/common.txt` |
| `api.txt` | API 路径段 (`/api/FUZZ`) | `/opt/wordlists/api.txt` | `./wordlists/api.txt` |
| `subdomains.txt` |虚拟主机模糊 (`Host: FUZZ.target`) | `/opt/wordlists/subdomains.txt` | `./wordlists/subdomains.txt` |
| `params.txt` |参数名称 (`?FUZZ=test`) | `/opt/wordlists/params.txt` | `./wordlists/params.txt` |

`WORDLISTS_DIR` / `FFUF_WORDLISTS_DIR` 指向图像中的 `/opt/wordlists`。
在本地运行（无 Docker）时，相同的文件位于 `./wordlists/`。

## 图像足迹和许可证

4 个捆绑的单词列表是为 ARTEX 内部策划的（未重新分发
第三方文件）并获得 **AGPL-3.0** 许可（与 ARTEX 相同）：

|文件 |条目 |大小（字节）|许可证|来源 |
|---|---:|---:|---|---|
| `common.txt` | 391 | 391 3,091 | 3,091 AGPL-3.0 | ARTEX 策划 |
| `api.txt` | 964 | 964 10,121 | 10,121 AGPL-3.0 | ARTEX 策划 |
| `subdomains.txt` | 453 | 453 3,160 | 3,160 AGPL-3.0 | ARTEX 策划 |
| `params.txt` | 949 | 949 9,641 | 9,641 AGPL-3.0 | ARTEX 策划 |
| **词汇表小计** | **2,757** | **26,013** | | |

列表文件仅包含条目，没有注释标题：ffuf 读取每一行，
包括 `#` 行，作为尝试的单词。

`Dockerfile` (`COPY wordlists/ /opt/wordlists/`) 也复制 `fetch-seclists.sh`
(~17 KB, AGPL-3.0) 和这个 `README.md` (~7 KB, AGPL-3.0); `.dockerignore`
不包括 `.cache/`、`upstream/` 和 `seclists/`。添加到 Docker 的总计
图像是 **~50 KB** （26,013 字节的单词列表）。

### 按需上游许可证 (`fetch-seclists.sh`)

上游社区列表均未捆绑在存储库中，发布
zips，或 Docker 镜像； `fetch-seclists.sh` 根据需要将它们下载到
git-ignored / `.dockerignore`-排除暂存空间：

|上游|许可证|
|---|---|
| `danielmiessler/SecLists` | MIT |
| `chrislockard/api_wordlist` | MIT |
| `n0kovo/n0kovo_subdomains` | GPL-3.0 |
|资产笔记 (`wordlists-cdn.assetnote.io`) | Apache-2.0（`commonspeak2-wordlists` / Assetnote 公共单词列表）|
| `six2dez/OneListForAll` |上游没有许可证文件 |
| `jhaddix` 要点 |上游没有许可证头 |

## 快速食谱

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

始终使用 `ingest_scan_output` (`ffuf-json`) 进行摄取，而不是粘贴原始数据
输出，并尊重任务的噪声配置文件（提示中的 `-rate`/`-t` 标志）。

## 按需社区等级 (`fetch-seclists.sh`)

捆绑的文件故意很小。要获得更大的参与度，请拉动
社区集 — SecLists、Assetnote、Jhaddix gists、OneListForAll、n0kovo、
chrislockard/api_wordlist — 每个桶合并并保持顺序
**唯一检查**：

```bash
./wordlists/fetch-seclists.sh --list    # inventory with sizes, no download
./wordlists/fetch-seclists.sh --check   # HEAD-check every URL, no download
./wordlists/fetch-seclists.sh --small   # fast tier, default (<1 MB)
./wordlists/fetch-seclists.sh --medium  # standard engagement tier (~55 MB)
./wordlists/fetch-seclists.sh --full    # deep tier (~400 MB: best-dns, 2m-subs, OLFA short, dir-list-big)
```

|等级 |内容 | API | DNS |参数|
|---|---|---|---|---|
| `--small` | seclists 常见 + raft-small-dirs | seclists api 端点 + api-seen-in-wild + mazen160 + apilist (objects/actions/paths/seen-in-wild) | seclists 前 5k | burp 参数名称 |
| `--medium` | + raft-large-dirs/files、OLFA 微、Jhaddix content_discovery | + assetnote apiroutes（日期文件）| + top-20k、n0kovo-small、Jhaddix 全部 | + assetnote 参数（日期文件）|
| `--full` | + dir-list-2.3-medium/big, OLFA 短 | — | + n0kovo medium/large/huge、best-dns 10M、2m-subs、assetnote 子域（日期文件）| — |

输出（临时空间、git 忽略、由脚本重新生成、从未提交）：

- `wordlists/.cache/<tier>/<bucket>/*.txt` — 原始下载
- `wordlists/upstream/<bucket>.txt` — 合并 ffuf 就绪集 (`content/api/dns/params.txt`)
- `wordlists/upstream/MANIFEST.txt` — 层、日期、固定修订、URL 和 sha256
  每个源和每个存储桶 in/unique/dupes-removed 都很重要

### 固定来源

每层的每个源都会根据脚本中存储的 sha256 进行检查，并且
没有固定哈希值的源将被拒绝。因此，一次运行会产生相同的字节，或者
失败并显示 `checksum mismatch`；上游数据永远不会悄无声息地改变。

- GitHub 源（SecLists、OneListForAll、n0kovo、chrislockard）固定到提交。
- 这两个 Jhaddix 要点已固定到要点修订版中。
- Assetnote `automated` 源固定到带日期的 CDN 文件 (`2026_08_27`)。
- 两个 Assetnote `manual` 文件（`best-dns-wordlist.txt`、`2m-subdomains.txt`）不是
  上游版本化。如果上游替换了一个，则运行在其校验和上失败，而不是
  使用新内容；其他一切均不受影响。

要移动到较新的上游数据，请更改脚本中的修订版本或文件
它的哈希值（下载文件并在其上运行 `sha256sum`）。如果固定的文件消失
上游运行失败并说明是哪一个。

所有结果都构建在暂存目录中，并仅在之后才移至 `wordlists/upstream/`
每次下载、校验和合并均成功。失败的跑步会留下之前的组并且
`MANIFEST.txt` 未受影响，因此两者始终匹配。

```bash
ffuf -u https://target/FUZZ -w wordlists/upstream/content.txt -mc 200,301,302,401,403 -of json -o ffuf.json
```

### 独特+大小写策略（为什么合并对 ffuf 保持正确）

- **唯一、完全匹配、区分大小写**：`Admin`、`ADMIN` 和 `admin`
  是三个不同的条目，并且全部保留 - 目标是
  区分大小写（`/Admin` 可以是与 `/admin` 不同的资源），
  所以合并**永远不会小写，永远不会大小写折叠，任何桶**。
- **首次出现获胜，保留顺序**：按频率排序的源
  （raft、assetnote、n0kovo）保持排名，因此点击率较早；
  后来的消息来源只是填补了空白（他们的欺骗行为被报告，而不是添加）。
- 规范化仅限于 CRLF 剥离、空白修剪、空
  行和 `#` 注释删除。每次运行都会打印每个桶
  `in / unique / dupes-removed (%)` 加上 MANIFEST 用于审核。
