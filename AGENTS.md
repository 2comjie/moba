# 项目约定（moba）

## 日志规范
- **禁止在日志键值对中使用 `=`**：阿里云日志服务（SLS）默认分词无法按 `=` 切分，所有日志键与值之间统一使用**空格**分隔，错误值优先使用 `%+v`（或使用 `logx.WithFields` / `WithError`）。
- **禁止手动拼接模块前缀**：`logx` 已自带文件路径与行号，日志消息正文直接描述事件，不带 `api:`、`gate:`、`account:` 等模块前缀。
  - 正确：`logx.Fatalf("rpc listen failed addr %s err %+v", env.RpcListenAddr, err)`
  - 错误：`logx.Fatalf("api: rpc listen failed addr=%s err=%v", env.RpcListenAddr, err)`
