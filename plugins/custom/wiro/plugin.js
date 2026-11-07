const RATIOS = ["1:1", "3:2", "2:3", "4:3", "3:4", "16:9", "9:16"];
const MODELS = {
  "Qwen-Image-2.1": { path: "qwen/qwen-image-2-1", count: 4, references: 10 },
  "gpt-image-2.5-sunburst": { path: "openai/gpt-image-2-5-sunburst", count: 10, references: 16 },
  "seedream-v5-pro-uncensored": { path: "bytedance/seedream-v5-pro-uncensored", count: 1, references: 10 },
};
// Presets from each model's public parameter schema, in RATIOS order.
const SIZES = {
  "gpt-image-2.5-sunburst": {
    "1k": ["1024x1024", "1536x1024", "1024x1536", "1280x960", "960x1280", "1280x720", "720x1280"],
    "2k": ["2048x2048", "2400x1600", "1600x2400", "2048x1536", "1536x2048", "2048x1152", "1152x2048"],
    "4k": ["2880x2880", "3456x2304", "2304x3456", "3200x2400", "2400x3200", "3840x2160", "2160x3840"],
  },
  "seedream-v5-pro-uncensored": {
    "1k": ["1024x1024", "1248x832", "832x1248", "1152x864", "864x1152", "1424x800", "800x1424", "1568x672"],
    "2k": ["2048x2048", "2496x1664", "1664x2496", "2368x1776", "1776x2368", "2816x1584", "1584x2816", "3136x1344"],
  },
};
const IMAGE_USAGE = {
  image_count: { type: "number", unit: "count", unitLabel: { en: "image", zh: "张" }, description: { en: "Image generation unit price", zh: "图片生成单价" } },
};
const RESOLUTION_USAGE = { enum: ["1k", "2k", "4k"], description: { en: "Output image resolution", zh: "输出图片分辨率" } };

export const meta = {
  apiVersion: 1,
  key: "wiro",
  name: "Wiro Images",
  icon: "text:W",
  version: "1.1.1",
  author: { name: "new-api" },
  description: { en: "Qwen, GPT Image and Seedream image generation and editing via Wiro", zh: "通过 Wiro 生成和编辑 Qwen、GPT Image 与 Seedream 图片" },
  website: "https://wiro.ai",
  baseUrl: "https://api.wiro.ai",
  models: Object.keys(MODELS),
  fetchMode: "per_task",
  auth: "api_key",
  routes: [],
  protocols: ["openai_image"],
  usageSchema: IMAGE_USAGE,
  usageProfiles: [
    { models: ["gpt-image-2.5-sunburst"], schema: {
      ...IMAGE_USAGE,
      resolution: RESOLUTION_USAGE,
      quality: { enum: ["low", "medium", "high", "xhigh", "max"], description: { en: "Output image quality", zh: "输出图片质量" } },
    } },
    { models: ["seedream-v5-pro-uncensored"], schema: {
      ...IMAGE_USAGE,
      resolution: { ...RESOLUTION_USAGE, enum: ["1k", "2k"] },
    } },
  ],
};

function imageModel(model) {
  if (!Object.hasOwn(MODELS, model)) throw new Error("Unsupported Wiro image model");
  return MODELS[model];
}

function imageCount(value, model) {
  const count = value === undefined ? 1 : value;
  if (!Number.isInteger(count) || count < 1 || count > imageModel(model).count)
    throw new Error("n must be an integer between 1 and " + imageModel(model).count);
  return count;
}

function enumField(value, options, name) {
  if (typeof value !== "string" || !options.includes(value)) throw new Error("Unsupported " + name);
  return value;
}

function numberField(value, min, max, name, integer) {
  if (typeof value !== "number" || !Number.isFinite(value) || value < min || value > max || (integer && !Number.isInteger(value)))
    throw new Error(name + " is outside the supported range");
  return value;
}

function imageURL(value) {
  if (typeof value !== "string" || !/^https?:\/\/[^\s,]+$/.test(value))
    throw new Error("image and mask must be public http(s) URLs");
  return { url: value };
}

function wiroHeaders(ctx) {
  const credentials = String(ctx.apiKey || "").split("|");
  if (credentials.length > 2 || credentials.some(function (value) { return !value || /\s/.test(value); }))
    throw new Error("Wiro channel credentials must be an API key or API key|API secret");
  const headers = { "x-api-key": credentials[0] };
  if (credentials.length === 2) {
    // Wiro accepts a random integer nonce. A fresh 48-bit nonce avoids sharing
    // signatures between submit and poll requests made in the same second.
    const nonce = String(parseInt(utils.uuid().replace(/-/g, "").slice(0, 12), 16));
    headers["x-nonce"] = nonce;
    headers["x-signature"] = utils.hmacSHA256(credentials[1] + nonce, credentials[0]);
  }
  return headers;
}

function imageRequest(ctx) {
  const model = ctx.upstreamModel || ctx.model;
  const config = imageModel(model);
  const gpt = model === "gpt-image-2.5-sunburst";
  const qwen = model === "Qwen-Image-2.1";
  const images = [];
  let mask;
  let req = {};
  if (ctx.body && ctx.body.kind === "json") {
    req = ctx.body.value;
    if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("JSON object required");
    if (req.image !== undefined) {
      const values = Array.isArray(req.image) ? req.image : [req.image];
      for (const value of values) images.push(imageURL(value));
    }
    if (req.mask !== undefined) mask = imageURL(req.mask);
  } else if (ctx.body && ctx.body.kind === "multipart") {
    for (const key of Object.keys(ctx.body.fields || {})) {
      const values = ctx.body.fields[key];
      if (key === "image" || key === "image[]") {
        for (const value of values) images.push(imageURL(value));
        continue;
      }
      if (values.length !== 1) throw new Error(key + " must be provided once");
      req[key] = values[0];
    }
    for (const key of ["n", "steps", "guidance_scale", "seed", "output_compression"]) {
      if (req[key] !== undefined) {
        if (!req[key].trim()) throw new Error(key + " must be a number");
        req[key] = Number(req[key]);
      }
    }
    if (req.stream === "false") req.stream = false;
    if (req.mask !== undefined) mask = imageURL(req.mask);
    for (const file of ctx.body.files || []) {
      if (/^image(\[\d*\])?$/.test(file.field)) images.push({ fileRef: file.ref });
      else if (file.field === "mask" && !mask) mask = { fileRef: file.ref };
      else throw new Error("Unsupported or repeated image file field");
    }
  } else throw new Error("JSON or multipart body required");

  const allowed = ["model", "prompt", "n", "size", "image", "mask", "response_format", "stream", "user", "aspect_ratio"];
  if (qwen) allowed.push("negative_prompt", "steps", "guidance_scale", "seed", "precision");
  else allowed.push("resolution", "output_format");
  if (gpt) allowed.push("quality", "background", "output_compression", "moderation");
  if (!gpt && !qwen) allowed.push("watermark");
  for (const key of Object.keys(req)) {
    if (!allowed.includes(key)) throw new Error("Unsupported image field: " + key);
  }
  if (typeof req.prompt !== "string" || !req.prompt.trim()) throw new Error("prompt is required");
  if (gpt && req.prompt.length > 32000) throw new Error("prompt must not exceed 32000 characters");
  if (req.stream !== undefined && req.stream !== false) throw new Error("stream is not supported");
  if (req.response_format !== undefined) enumField(req.response_format, ["url", "b64_json"], "response_format");
  if (images.length > config.references) throw new Error("Too many reference images; maximum " + config.references);
  if (ctx.operation === "edit" && images.length === 0) throw new Error("image is required for editing");
  if (mask && (!gpt || images.length === 0)) throw new Error("mask requires GPT Image with a reference image");

  const params = { prompt: req.prompt };
  const count = imageCount(req.n, model);
  if (qwen || gpt) params.samples = count;
  let resolution = req.resolution;
  let ratio = req.aspect_ratio;
  if (req.size !== undefined && req.size !== "auto") {
    if (typeof req.size !== "string") throw new Error("size must be a string");
    if (qwen) {
      const match = /^(\d+)x(\d+)$/.exec(req.size);
      if (!match || ratio !== undefined) throw new Error("Use a pixel size or aspect_ratio for Qwen");
      params.width = numberField(Number(match[1]), 8, 2752, "width", true);
      params.height = numberField(Number(match[2]), 8, 2752, "height", true);
      if (params.width % 8 || params.height % 8) throw new Error("Qwen dimensions must be multiples of 8");
    } else {
      let matched = false;
      for (const tier of Object.keys(SIZES[model])) {
        const index = SIZES[model][tier].indexOf(req.size);
        if (index < 0) continue;
        const sizeRatio = RATIOS.concat(["21:9"])[index];
        if ((resolution !== undefined && resolution !== tier) || (ratio !== undefined && ratio !== sizeRatio))
          throw new Error("size conflicts with resolution or aspect_ratio");
        resolution = tier;
        ratio = sizeRatio;
        matched = true;
        break;
      }
      if (!matched) throw new Error("Unsupported size; use a model preset or resolution and aspect_ratio");
    }
  }
  if (qwen) {
    if (params.width === undefined) params.aspectRatio = enumField(ratio === undefined ? "auto" : ratio, ["auto"].concat(RATIOS), "aspect_ratio");
    if (req.negative_prompt !== undefined) {
      if (typeof req.negative_prompt !== "string") throw new Error("negative_prompt must be a string");
      params.negativePrompt = req.negative_prompt;
    }
    if (req.steps !== undefined) params.steps = numberField(req.steps, 1, 100, "steps", true);
    if (req.guidance_scale !== undefined) params.scale = numberField(req.guidance_scale, 1, 10, "guidance_scale", false);
    if (req.seed !== undefined) params.seed = numberField(req.seed, 0, 9999999999, "seed", true);
    if (req.precision !== undefined) params.precision = enumField(req.precision, ["bf16", "fp16", "fp32"], "precision");
  } else {
    params.resolution = enumField(resolution === undefined ? "1k" : resolution, Object.keys(SIZES[model]), "resolution");
    params[gpt ? "ratio" : "aspectRatio"] = enumField(ratio === undefined ? "1:1" : ratio, gpt ? RATIOS : RATIOS.concat(["21:9"]), "aspect_ratio");
    params.outputFormat = enumField(req.output_format === undefined ? (gpt ? "png" : "jpeg") : req.output_format, gpt ? ["png", "jpeg", "webp"] : ["png", "jpeg"], "output_format");
    if (gpt) {
      params.quality = enumField(req.quality === undefined ? "low" : req.quality, ["low", "medium", "high", "xhigh", "max"], "quality");
      if (req.background !== undefined) params.background = enumField(req.background, ["auto", "opaque", "transparent"], "background");
      if (params.background === "transparent" && params.outputFormat === "jpeg") throw new Error("transparent background requires png or webp");
      if (req.output_compression !== undefined) params.outputCompression = numberField(req.output_compression, 0, 100, "output_compression", true);
      if (req.moderation !== undefined) params.moderation = enumField(req.moderation, ["auto", "low"], "moderation");
    } else {
      if (req.watermark !== undefined && ![true, false, "true", "false"].includes(req.watermark)) throw new Error("watermark must be true or false");
      params.watermark = req.watermark === undefined ? "false" : String(req.watermark);
    }
  }
  return { kind: "submit", model: ctx.model, action: images.length ? "image_to_image" : "text_to_image", requestBody: { parameters: params, images: images, mask: mask } };
}

function imageOutputs(body) {
  const task = body && Array.isArray(body.tasklist) && body.tasklist.length === 1 ? body.tasklist[0] : null;
  const outputs = task && Array.isArray(task.outputs) ? task.outputs : [];
  const images = [];
  for (const output of outputs) {
    if (!output || typeof output.contenttype !== "string" || !output.contenttype.startsWith("image/") || typeof output.url !== "string" || !/^https?:\/\/\S+$/.test(output.url)) continue;
    images.push({ url: output.url });
  }
  return images;
}

function upstreamError(ctx, text, fallback) {
  if (typeof text !== "string" || !text.trim()) return fallback;
  let message = text.trim();
  for (const secret of String(ctx.apiKey || "").split("|")) {
    if (secret.length >= 8) message = message.split(secret).join("[redacted]");
  }
  return message.replace(/[$€£]\s*\d[\d,.]*/g, "[redacted]").slice(0, 2000);
}

export const protocols = {
  openai_image: {
    decodeRequest: imageRequest,
    render: function (ctx, task) { return { created: task.created_at, data: imageOutputs(task.data) }; },
  },
};

export function buildSubmitRequest(ctx) {
  const model = ctx.upstreamModel || ctx.model;
  imageCount(ctx.requestBody.parameters.samples, model);
  const descriptor = {
    url: ctx.baseUrl.replace(/\/+$/, "").replace(/\/v1$/, "") + "/v1/Run/" + imageModel(model).path,
    method: "POST",
    headers: wiroHeaders(ctx),
  };
  const req = ctx.requestBody;
  if (!req.images.some(function (image) { return image.fileRef; }) && !(req.mask && req.mask.fileRef)) {
    descriptor.headers["Content-Type"] = "application/json";
    descriptor.body = { ...req.parameters, inputImage: req.images.map(function (image) { return image.url; }) };
    if (model === "gpt-image-2.5-sunburst") descriptor.body.inputImageMask = req.mask ? [req.mask.url] : [];
    return descriptor;
  }
  descriptor.bodyType = "multipart";
  descriptor.parts = Object.keys(req.parameters).map(function (key) { return { name: key, value: req.parameters[key] }; });
  for (const image of req.images) descriptor.parts.push(image.fileRef ? { name: "inputImage", fileRef: image.fileRef } : { name: "inputImage", value: image.url });
  if (req.mask) descriptor.parts.push(req.mask.fileRef ? { name: "inputImageMask", fileRef: req.mask.fileRef } : { name: "inputImageMask", value: req.mask.url });
  return descriptor;
}

export function parseSubmitResponse(ctx, response) {
  const body = response.body;
  if (!body || body.result !== true || typeof body.taskid !== "string" || !body.taskid.trim()) {
    const error = body && Array.isArray(body.errors) ? body.errors.find(function (item) { return item && typeof item.message === "string" && item.message.trim(); }) : null;
    throw new Error(upstreamError(ctx, error && error.message, "Wiro did not accept the image task"));
  }
  return { taskId: body.taskid, taskData: { status: "task_queue" } };
}

export function buildQueryRequest(ctx) {
  return {
    url: ctx.baseUrl.replace(/\/+$/, "").replace(/\/v1$/, "") + "/v1/Task/Detail",
    method: "POST",
    headers: { ...wiroHeaders(ctx), "Content-Type": "application/json" },
    body: { taskid: ctx.taskId },
  };
}

export function parseTaskResult(ctx, body) {
  if (!body || body.result !== true || !Array.isArray(body.tasklist) || body.tasklist.length !== 1) return { status: "UNKNOWN" };
  const task = body.tasklist[0];
  if (!task || task.id !== ctx.taskId) return { status: "UNKNOWN" };
  if (task.status === "task_cancel") return { status: "FAILURE", reason: "Image generation was cancelled" };
  if (task.status === "task_postprocess_end") {
    if (task.pexit === undefined || task.pexit === null || task.pexit === "") return { status: "UNKNOWN" };
    if (String(task.pexit) !== "0") {
      const error = typeof task.debugerror === "string" && task.debugerror.trim() ? task.debugerror : task.debugoutput;
      return { status: "FAILURE", reason: upstreamError(ctx, error, "Image generation failed") };
    }
    const images = imageOutputs(body);
    if (!images.length) return { status: "FAILURE", reason: "Image generation returned no images" };
    return { status: "SUCCESS", progress: "100%", url: images[0].url };
  }
  if (task.status === "task_queue") return { status: "QUEUED" };
  const active = ["task_accept", "task_preprocess_start", "task_preprocess_end", "task_assign", "task_start", "task_output", "task_error", "task_output_full", "task_error_full", "task_end", "task_postprocess_start"];
  return { status: active.includes(task.status) ? "IN_PROGRESS" : "UNKNOWN" };
}

export function extractUsage(ctx) {
  const model = ctx.upstreamModel || ctx.model;
  const params = ctx.requestBody.parameters;
  const facts = { image_count: imageCount(params.samples, model) };
  if (ctx.usagePurpose === "billing_ratios") return facts;
  if (model !== "Qwen-Image-2.1") facts.resolution = params.resolution;
  if (model === "gpt-image-2.5-sunburst") facts.quality = params.quality;
  return facts;
}

export function extractUsageOnComplete(ctx, result, body) {
  if (result.Status !== "SUCCESS" && result.status !== "SUCCESS") return {};
  const count = imageOutputs(body).length;
  // Empty or out-of-range output counts keep the host's reserved quantity.
  if (count < 1 || count > imageModel(ctx.upstreamModel || ctx.model).count) return {};
  return { image_count: count };
}
