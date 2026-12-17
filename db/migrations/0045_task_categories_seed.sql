-- The task categories an installation starts with: one per kind of security
-- work, in the order the work appears in a delivery pipeline, from static and
-- dependency analysis up to human verification. Each carries the initialization
-- info the create-task form copies: the text a task starts from, the settings
-- it presets, and the project resources it expects. A required resource blocks
-- the creation when the project lacks it; the others are prefilled when the
-- project has them.
--
--   repo_url        the source repository to audit
--   deploy_urls     the running application or interfaces to test
--   prod_urls       production addresses: shown for a deliberate choice, never required
--
-- A category of the same name that already exists is kept as it is, so an
-- installation keeps the types it folded from its templates (0044) or wrote
-- itself, and a second run adds nothing. The rows are ordinary categories: an
-- operator may rename, edit or delete them.
INSERT INTO task_categories(name, nkey, description, goal, intercept_rules, task_defaults, resource_fields)
SELECT seed.name, lower(seed.name), seed.description, seed.goal, '[]'::jsonb, seed.task_defaults, seed.resource_fields
FROM (VALUES
    (
        '静态应用安全测试（SAST）',
        '归类：静态/依赖。扫描对象：源代码、字节码、二进制文件。方法/定位：白盒，不执行程序。典型阶段：编码、提交、构建。',
        '发现并验证代码缺陷与安全漏洞：SQL 注入、XSS、缓冲区溢出、硬编码密钥、路径遍历等。',
        '{}'::jsonb,
        '[{"key":"repo_url","required":true},{"key":"repo_ref","required":false},{"key":"package_name","required":false}]'::jsonb
    ),
    (
        '软件成分分析（SCA）/ 包引用扫描',
        '归类：静态/依赖。扫描对象：开源与第三方组件、直接与传递依赖、清单/锁定文件。方法/定位：白盒，解析依赖树。典型阶段：构建、依赖更新、持续监控。',
        '发现包引用与供应链安全漏洞：已知 CVE、许可证合规、依赖维护风险，并生成 SBOM。',
        '{}'::jsonb,
        '[{"key":"repo_url","required":true},{"key":"repo_ref","required":false}]'::jsonb
    ),
    (
        '动态应用安全测试（DAST）',
        '归类：动态。扫描对象：运行中的应用、外部接口与页面。方法/定位：黑盒，模拟攻击者从外部测试。典型阶段：测试、预发布、运行环境。',
        '发现运行时安全漏洞：注入、XSS、认证与会话缺陷、API 安全问题等。',
        '{"task_mode":"coverage","coverage_profile":"web_api"}'::jsonb,
        '[{"key":"deploy_urls","required":true},{"key":"prod_urls","required":false}]'::jsonb
    ),
    (
        '交互式应用安全测试（IAST）',
        '归类：动态。扫描对象：运行中的应用及代码上下文，通常通过运行时探针。方法/定位：灰盒，运行时监控 + 代码定位。典型阶段：测试执行阶段。',
        '发现真实执行路径上的漏洞并精确定位代码位置，保持较低误报。',
        '{}'::jsonb,
        '[{"key":"deploy_urls","required":true},{"key":"repo_url","required":false},{"key":"prod_urls","required":false}]'::jsonb
    ),
    (
        '机密扫描（Secret Scanning）',
        '归类：专项。扫描对象：代码仓库、Git 历史、提交记录、PR 中的敏感凭据。方法/定位：模式匹配与凭据检测。典型阶段：提交、推送、代码审查、持续扫描。',
        '发现敏感凭据泄露：API 密钥、访问令牌、私钥、密码等。',
        '{}'::jsonb,
        '[{"key":"repo_url","required":true},{"key":"repo_ref","required":false}]'::jsonb
    ),
    (
        'API 安全测试',
        '归类：专项。扫描对象：RESTful API、GraphQL、WebSocket 等接口。方法/定位：专用 API 测试，常结合 DAST/IAST。典型阶段：测试、预发布、运行阶段。',
        '发现接口安全漏洞：认证绕过、对象级授权缺陷（BOLA/IDOR）、速率限制缺失、批量赋值、SSRF 等。',
        '{"task_mode":"coverage","coverage_profile":"web_api"}'::jsonb,
        '[{"key":"deploy_urls","required":true},{"key":"prod_urls","required":false}]'::jsonb
    ),
    (
        '渗透测试',
        '归类：人工验证。扫描对象：运行中的系统与业务逻辑。方法/定位：人工或人机结合，模拟真实攻击链。典型阶段：上线前、重大变更后、定期评估。',
        '发现可利用的漏洞组合、业务逻辑缺陷，以及自动化工具难以覆盖的深层问题。',
        '{}'::jsonb,
        '[{"key":"deploy_urls","required":true},{"key":"prod_urls","required":false},{"key":"package_name","required":false}]'::jsonb
    )
) AS seed(name, description, goal, task_defaults, resource_fields)
ON CONFLICT (nkey) DO NOTHING;
