# What2EatAI

下班晚餐推荐助手 MVP：固定办公区、本地模拟餐厅数据、规则筛选 + DeepSeek 对话。

## 启动

没有 API Key 也可以运行本地规则演示：

```bash
go run .
```

然后打开 <http://localhost:8080>。

如需启用 DeepSeek，请在启动前设置环境变量，不要把 Key 写进代码：

```bash
export DEEPSEEK_API_KEY="你的新Key"
go run .
```

也可以复制 `.env.example`，由你使用的终端或 IDE 注入变量。服务会先用规则筛选候选餐厅，再把候选交给 DeepSeek 生成对话；如果 API 调用失败，会自动回退到本地规则回复。
