# API 文档

请使用服务提供方给出的基础地址：

```text
https://<API_BASE_URL>
```

所有接口均使用 Bearer Token 鉴权：

```http
Authorization: Bearer YOUR_API_KEY
Content-Type: application/json
```

## 按能力浏览

| 能力 | 文档 | 主要接口 |
| --- | --- | --- |
| 模型 | 本页 | `GET /v1/models` |
| 图像 | [图像模型接口手册](./image-models) | `POST /v1/images/generations/`、`POST /v1/images/edits/` |
| Gemini 图像 | [图像模型接口手册](./image-models) | `POST /v1beta/models/{model}:generateContent` |
| Dola 图像 | [Dola Seedream 5.0 Pro](./dola-seedream-5) | `POST /v1/images/generations` |
| Seedance 视频 | [Seedance 视频 API](./seedance/) | `POST /v1/videos`、`GET /v1/videos/{id}` |
| Seedance 素材 | [素材文件 API](./seedance/files) | `POST /v1/files`、`GET /v1/files/{file_id}` |
| MiniMax H3 | [MiniMax H3 视频 API](./minimax/) | 创建、查询、取消、下载和二次采样 |

::: tip
请求示例中的地址和密钥均为占位符，请替换为服务提供方给出的实际值。请勿把真实 API Key 写入代码仓库。
:::
