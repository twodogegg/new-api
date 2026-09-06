# 用户操作手册

## 注册与登录

打开[控制台](https://your-api-domain.example)，完成注册或登录。

## 创建与管理 API Key

进入 [API Key 管理](https://your-api-domain.example/keys)，创建用于应用调用的密钥。若设置了模型范围、有效期或 IP 限制，调用时须满足相应条件。

在应用中使用 `Authorization: Bearer YOUR_API_KEY` 传递密钥。建议为不同应用创建独立密钥，便于管理；停止使用的密钥可在管理页面禁用或删除。

## 查询模型与调用记录

使用[模型查询接口](../api/models)查看当前密钥可访问的模型，复制返回的 `id` 作为请求中的模型名称。

在[使用日志](https://your-api-domain.example/usage-logs)查看调用记录。排查问题时记录接口路径、模型名、请求时间和错误响应；不要将完整密钥发送给他人。

## 发起调用

首次接入请按[快速开始](./quick-start)执行完整示例。各接口的参数、素材格式与返回字段见 [API 文档](../api/)。
