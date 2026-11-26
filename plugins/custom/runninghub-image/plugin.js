const MODEL = "qwen-image-2.1-runninghub";
const WORKFLOW_ID = "2125923289074847746";
const MAX_IMAGES = 10;
// Top-level LoadImage node IDs from the exported workflow. The encoder exposes
// images.image_1 ... images.image_10, so a third reference only needs a new
// loader node connected to images.image_3.
const REFERENCE_NODE_IDS = ["470", "475", "476"];
const MAX_REFERENCE_BYTES = 10 * 1024 * 1024;
const QUALITY_STEPS = { low: 20, medium: 35, high: 50, xhigh: 65, max: 80, auto: 35 };
const SIZES = {
  "1:1": ["1024x1024", "2048x2048", "2880x2880"],
  "3:2": ["1008x672", "3072x2048", "3504x2336"],
  "2:3": ["672x1008", "2048x3072", "2336x3504"],
  "4:3": ["1024x768", "2048x1536", "3264x2448"],
  "3:4": ["768x1024", "1536x2048", "2448x3264"],
  "16:9": ["1280x720", "2048x1152", "3840x2160"],
  "9:16": ["720x1280", "1152x2048", "2160x3840"],
};

export const meta = {
  apiVersion: 1,
  key: "runninghub-image",
  name: "RunningHub Image",
  version: "1.0.1",
  author: { name: "RunningHub Image Integration" },
  description: { en: "Qwen Image generation and editing through RunningHub", zh: "通过 RunningHub 生成和编辑 Qwen 图像" },
  baseUrl: "https://www.runninghub.cn",
  models: [MODEL],
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: {
    image_count: {
      type: "number", unit: "count",
      description: { en: "Image generation or editing unit price", zh: "图片生成或编辑单价" },
    },
  },
};

function imageSize(input) {
  const resolution = input.resolution ?? "1k";
  const ratio = input.aspect_ratio ?? "1:1";
  const tier = ["1k", "2k", "4k"].indexOf(resolution);
  if (tier < 0) throw new Error("resolution must be 1k, 2k, or 4k");
  if (typeof ratio !== "string" || !Object.hasOwn(SIZES, ratio)) throw new Error("Unsupported aspect_ratio");
  const preset = SIZES[ratio][tier];
  const size = input.size == null || input.size === "auto" ? preset : input.size;
  const match = typeof size === "string" && /^(\d{3,4})x(\d{3,4})$/.exec(size);
  if (!match) throw new Error("size must be auto or WIDTHxHEIGHT");
  const width = Number(match[1]);
  const height = Number(match[2]);
  if (Math.min(width, height) < 256 || Math.max(width, height) > 3840 ||
      width % 16 || height % 16 || Math.max(width, height) > Math.min(width, height) * 3 ||
      width * height > 8294400)
    throw new Error("size exceeds the supported image dimensions");
  if (size !== preset && (input.resolution != null || input.aspect_ratio != null))
    throw new Error("size conflicts with resolution or aspect_ratio");
  return { width, height };
}

function referenceImages(body, input) {
  if (body.kind === "multipart") {
    if (body.files.some(file => file.field === "mask")) throw new Error("This workflow does not support masks");
    return body.files.filter(file => file.field === "image" || file.field === "image[]").map(file => {
      if (file.size < 1 || file.size > MAX_REFERENCE_BYTES)
        throw new Error("Each reference image must be between 1 byte and 10 MiB");
      return { __fileRef: file.ref, encoding: "base64", maxBytes: MAX_REFERENCE_BYTES };
    });
  }
  const images = input.images ?? input.image;
  if (images == null) return [];
  return (Array.isArray(images) ? images : [images]).map(image => {
    const url = typeof image === "string" ? image : image?.image_url;
    const host = typeof url === "string" && url.length <= 8192 &&
      /^https?:\/\/([a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,})(?:[/?#][^\s]*)?$/i.exec(url);
    if (!host || /\.(local|localhost|internal|test|invalid|example)$/i.test(host[1]))
      throw new Error("Reference images must use public HTTP or HTTPS URLs");
    return url;
  });
}

export const protocols = {
  openai_image: {
    decodeRequest(ctx) {
      const body = ctx.body;
      const multipart = body.kind === "multipart";
      const input = multipart
        ? Object.fromEntries(Object.entries(body.fields).map(([key, values]) => [key, values[0]]))
        : body.value;
      if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("An image request body is required");
      if (typeof input.prompt !== "string" || !input.prompt.trim() || input.prompt.length > 32000)
        throw new Error("prompt must contain 1 to 32000 characters");
      if (ctx.stream || input.stream === true || input.stream === "true")
        throw new Error("This workflow does not support streaming");
      if (input.mask != null) throw new Error("This workflow does not support masks");
      if (![undefined, null, "auto", "opaque"].includes(input.background))
        throw new Error("background must be auto or opaque for this workflow");
      if (input.moderation != null && !["auto", "low"].includes(input.moderation))
        throw new Error("moderation must be auto or low");
      const n = multipart && /^\d+$/.test(input.n) ? Number(input.n) : input.n ?? 1;
      if (!Number.isInteger(n) || n < 1 || n > MAX_IMAGES)
        throw new Error("n must be an integer between 1 and " + MAX_IMAGES);
      const quality = input.quality ?? "auto";
      if (typeof quality !== "string" || !Object.hasOwn(QUALITY_STEPS, quality)) throw new Error("Unsupported quality");
      const outputFormat = input.output_format ?? "png";
      if (!["png", "jpeg", "webp"].includes(outputFormat)) throw new Error("output_format must be png, jpeg, or webp");
      if (input.response_format != null && !["url", "b64_json"].includes(input.response_format))
        throw new Error("response_format must be url or b64_json");
      const compression = multipart && /^\d+$/.test(input.output_compression)
        ? Number(input.output_compression) : input.output_compression;
      if (compression != null && (!Number.isInteger(compression) || compression < 0 || compression > 100))
        throw new Error("output_compression must be an integer between 0 and 100");
      const images = referenceImages(body, input);
      if (images.length > REFERENCE_NODE_IDS.length || (ctx.operation === "edit" && images.length === 0))
        throw new Error("Image edits require one to three reference images");
      return {
        kind: "submit", model: ctx.model, action: ctx.operation === "edit" ? "image_edit" : "image_generation",
        requestBody: { prompt: input.prompt, ...imageSize(input), n, steps: QUALITY_STEPS[quality], images },
      };
    },
    render(ctx, task) {
      const input = ctx.body.kind === "multipart" ? ctx.body.fields : ctx.body.value;
      const format = (ctx.body.kind === "multipart" ? input.output_format?.[0] : input.output_format) ?? "png";
      const compression = ctx.body.kind === "multipart" ? input.output_compression?.[0] : input.output_compression;
      return { data: imageURLs(task.data).map(url => {
        if (format === "png") return { url };
        const process = "image/format," + format + (compression == null ? "" : "/quality,Q_" + Math.max(1, Number(compression)));
        return { url: url + (url.includes("?") ? "&" : "?") + "x-tos-process=" + process };
      }) };
    },
  },
};

export function buildSubmitRequest(ctx) {
  const { prompt, width, height, n, steps, images } = ctx.requestBody;
  const encoder = { prompt, negative_prompt: "", resolution: 0, vae: ["459:454", 0], clip: ["459:453", 0] };
  // Keep the model and sampler from the exported workflow. Remove the example
  // reference inputs and comparison node, and make the output dimensions explicit.
  const graph = {
    "459:451": { class_type: "UNETLoader", inputs: { unet_name: "qwen-image-2.1-UC-int8_convrot.safetensors", weight_dtype: "default" } },
    "459:453": { class_type: "CLIPLoader", inputs: { clip_name: "qwen3vl_8b_bf16.safetensors", type: "qwen_image", device: "default" } },
    "459:454": { class_type: "VAELoader", inputs: { vae_name: "qwen_image_2.1_vae_bf16.safetensors" } },
    "459:456": { class_type: "EmptyLatentImage", inputs: { width, height, batch_size: n } },
    "459:457": { class_type: "VAEDecode", inputs: { samples: ["459:458", 0], vae: ["459:454", 0] } },
    "459:458": { class_type: "KSampler", inputs: {
      scheduler: "simple", sampler_name: "res_multistep", steps, cfg: 1, denoise: 1,
      seed: Math.floor(Math.random() * 1125899906842624), latent_image: ["459:456", 0],
      model: ["459:469", 0], positive: ["459:474", 0], negative: ["459:474", 1],
    } },
    "459:469": { class_type: "QwenImage21Cache", inputs: { dtype: "default", device: "auto", model: ["459:451", 0] } },
    "459:474": { class_type: "TextEncodeQwenImage21", inputs: encoder },
    "461": { class_type: "SaveImageAdvanced", inputs: {
      filename_prefix: "Qwen_image_2.1", images: ["459:457", 0], format: "png",
      "format.bit_depth": "8-bit", "format.channels": "auto", "format.input_color_space": "sRGB",
    } },
  };
  const nodeInfoList = images.map((image, index) => {
    const nodeId = REFERENCE_NODE_IDS[index];
    graph[nodeId] = { class_type: typeof image === "string" ? "LoadImage" : "ETN_LoadImageBase64", inputs: { image: "" } };
    encoder["images.image_" + (index + 1)] = [nodeId, 0];
    return { nodeId, fieldName: "image", fieldValue: image };
  });
  return {
    method: "POST",
    url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/create",
    headers: { "Content-Type": "application/json" },
    body: { apiKey: ctx.apiKey, workflowId: WORKFLOW_ID, workflow: JSON.stringify(graph), nodeInfoList, instanceType: "default" },
  };
}

export function parseSubmitResponse(_ctx, response) {
  const body = response.body;
  if (body?.code !== 0) throw new Error("RunningHub rejected the image request (code " + String(body?.code ?? "unknown") + ")");
  const taskId = body.data?.taskId;
  if (typeof taskId !== "string" || !/^\d+$/.test(taskId))
    throw new Error("RunningHub did not return an image task ID");
  return { taskId };
}

export function buildQueryRequest(ctx) {
  return {
    method: "POST",
    url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/query",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey },
    body: { taskId: ctx.taskId },
  };
}

function imageURLs(body) {
  if (!Array.isArray(body?.results)) return [];
  return [...new Set(body.results.filter(result =>
    result?.nodeId === "461" && result.outputType === "png" &&
    typeof result.url === "string" && /^https:\/\/rh-comfyui\d+\.tos-cn-beijing\.volces\.com\/[^\s#]+$/.test(result.url)
  ).map(result => result.url))];
}

export function parseTaskResult(_ctx, body) {
  switch (body?.status) {
    case "QUEUED": return { status: "QUEUED" };
    case "RUNNING": return { status: "IN_PROGRESS" };
    case "SUCCESS":
      return imageURLs(body).length > 0
        ? { status: "SUCCESS", progress: "100%" }
        : { status: "FAILURE", reason: "RunningHub returned no usable images" };
    case "FAILED":
      return { status: "FAILURE", reason: "RunningHub image generation failed (code " + String(body.errorCode || "unknown") + ")" };
    case "CANCEL":
    case "CANCELLED": return { status: "FAILURE", reason: "Image task was cancelled" };
    default: return { status: "UNKNOWN" };
  }
}

export function extractUsage(ctx) {
  return { image_count: ctx.requestBody.n };
}

export function extractUsageOnComplete(_ctx, result, body) {
  if (result.status !== "SUCCESS") return null;
  const count = imageURLs(body).length;
  return count > 0 && count <= MAX_IMAGES ? { image_count: count } : null;
}
