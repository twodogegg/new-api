// ZKAI (zkki.net) image generation and editing through the OpenAI image protocol.
//
// The vendor answers image requests asynchronously: a submission returns
// {id, status} immediately (Prefer: respond-async) and the result is polled
// from the retrieve route that matches the submitted operation. Its
// synchronous image path drops the connection after about two minutes, so the
// driver always submits asynchronously and lets the host poll the task.

const MODEL = "dola-seedream-5-0-pro-260628-ep";
const MODEL_ALIASES = { "seedream-v5-pro-n": MODEL };
const MAX_IMAGES = 128;
const MIN_PIXELS = 921600;
const MAX_REFERENCE_BYTES = 20 * 1024 * 1024;
const OPTIONAL_FIELDS = [
  "size",
  "aspect_ratio",
  "quality",
  "background",
  "output_format",
  "moderation",
  "input_fidelity",
  "partial_images",
];

const IMAGE_FIELD = /^(image|images|input_reference)(\[\d*\])?$/;

function baseURL(ctx) {
  return String(ctx.baseUrl || "").replace(/\/+$/, "").replace(/\/v1$/, "");
}

/** Public aliases resolve to the single upstream model ID the vendor exposes. */
function upstreamModel(ctx) {
  const model = ctx.upstreamModel || ctx.model;
  return MODEL_ALIASES[model] || model;
}

function firstValues(fields) {
  const input = {};
  for (const key of Object.keys(fields || {})) {
    const values = fields[key];
    if (Array.isArray(values) && values.length) input[key] = values[0];
  }
  return input;
}

function numeric(value, name) {
  const number = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(number)) throw new Error(name + " must be a number");
  return number;
}

function boolean(value, name) {
  if (value === true || value === "true") return true;
  if (value === false || value === "false") return false;
  throw new Error(name + " must be true or false");
}

function referenceValue(value) {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    const url = value.image_url ?? value.url;
    if (typeof url === "string") value = url;
    else throw new Error("Reference images must be URL strings or {image_url} objects");
  }
  if (typeof value !== "string" || !/^(https?:\/\/\S+|data:image\/[\w.+-]+;base64,\S+)$/i.test(value))
    throw new Error("Reference images must use public HTTP(S) URLs or data URLs");
  return value;
}

function referenceList(value) {
  if (value === undefined || value === null) return [];
  const list = Array.isArray(value) ? value : [value];
  return list.map(referenceValue);
}

/** Map a multipart file onto the JSON request body as a data URL. */
function fileReference(file) {
  if (!file || typeof file.ref !== "string" || !file.ref) throw new Error("A reference image upload is missing");
  if (file.size != null && (file.size < 1 || file.size > MAX_REFERENCE_BYTES))
    throw new Error("Each reference image must be between 1 byte and 20 MiB");
  const placeholder = { __fileRef: file.ref, encoding: "dataUrl", maxBytes: MAX_REFERENCE_BYTES };
  if (typeof file.mimeType === "string" && file.mimeType.startsWith("image/")) placeholder.mimeType = file.mimeType;
  return placeholder;
}

function decodeRequest(ctx) {
  const body = ctx.body;
  const multipart = Boolean(body) && body.kind === "multipart";
  if (!body || (body.kind !== "json" && body.kind !== "multipart"))
    throw new Error("An image request body is required");

  const input = multipart ? firstValues(body.fields) : body.value;
  if (!input || typeof input !== "object" || Array.isArray(input))
    throw new Error("An image request body is required");
  if (typeof input.prompt !== "string" || !input.prompt.trim())
    throw new Error("prompt must contain at least one character");
  if (ctx.stream || boolean(input.stream === undefined ? false : input.stream, "stream"))
    throw new Error("This image model does not support streaming");
  if (input.response_format !== undefined && !["url", "b64_json"].includes(input.response_format))
    throw new Error("response_format must be url or b64_json");

  const n = numeric(input.n === undefined ? 1 : input.n, "n");
  if (!Number.isInteger(n) || n < 1 || n > MAX_IMAGES)
    throw new Error("n must be an integer between 1 and " + MAX_IMAGES);

  if (input.size !== undefined && input.size !== "auto") {
    const size = String(input.size);
    const match = /^(\d{2,5})x(\d{2,5})$/.exec(size);
    if (match) {
      const width = Number(match[1]);
      const height = Number(match[2]);
      if (width * height < MIN_PIXELS)
        throw new Error("size must cover at least " + MIN_PIXELS + " pixels");
    }
  }

  const images = referenceList(input.image).concat(referenceList(input.images), referenceList(input.input_reference));
  let mask = input.mask === undefined || input.mask === null ? undefined : referenceValue(input.mask);
  if (multipart) {
    for (const file of body.files || []) {
      if (IMAGE_FIELD.test(file.field)) images.push(fileReference(file));
      else if (file.field === "mask" && !mask) mask = fileReference(file);
      else throw new Error("Unsupported image file field: " + file.field);
    }
  }
  if (ctx.operation === "edit" && images.length === 0)
    throw new Error("Image editing requires at least one reference image");

  const outputCompression = input.output_compression;
  const requestBody = {
    prompt: input.prompt,
    n,
    images,
    mask,
  };
  if (outputCompression !== undefined) {
    const compression = numeric(outputCompression, "output_compression");
    if (!Number.isInteger(compression) || compression < 0 || compression > 100)
      throw new Error("output_compression must be an integer between 0 and 100");
    requestBody.output_compression = compression;
  }
  for (const field of OPTIONAL_FIELDS) {
    if (input[field] !== undefined) requestBody[field] = input[field];
  }
  if (input.watermark !== undefined) requestBody.watermark = boolean(input.watermark, "watermark");

  return {
    kind: "submit",
    model: ctx.model,
    action: ctx.operation === "edit" ? "image_edit" : "image_generation",
    requestBody,
  };
}

function imageEntries(body) {
  const entries = [];
  const data = body && Array.isArray(body.data) ? body.data : [];
  for (const entry of data) {
    if (!entry || typeof entry !== "object") continue;
    if (typeof entry.url === "string" && /^https?:\/\//i.test(entry.url)) entries.push({ url: entry.url });
    else if (typeof entry.b64_json === "string" && entry.b64_json) entries.push({ b64_json: entry.b64_json });
  }
  return entries;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "";
  const error = body.error;
  if (typeof error === "string" && error.trim()) return error.trim();
  if (error && typeof error === "object") {
    const message = error.message ?? error.detail ?? error.code;
    if (typeof message === "string" && message.trim()) return message.trim();
  }
  for (const key of ["detail", "message", "code"]) {
    if (typeof body[key] === "string" && body[key].trim()) return body[key].trim();
  }
  return "";
}

export const meta = {
  apiVersion: 1,
  key: "zkki-image",
  name: "ZKAI Images",
  icon: "text:ZK",
  version: "1.0.1",
  author: { name: "Darl" },
  description: {
    en: "Seedream image generation and editing through ZKAI with asynchronous task polling",
    zh: "通过 ZKAI 异步任务轮询生成和编辑 Seedream 图片",
  },
  website: "https://www.zkki.net",
  baseUrl: "https://api.zkki.net",
  models: [MODEL, "seedream-v5-pro-n"],
  fetchMode: "per_task",
  auth: "api_key",
  protocols: ["openai_image"],
  usageSchema: {
    image_count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "image", zh: "张" },
      description: { en: "Image generation unit price", zh: "图片生成单价" },
    },
  },
};

export const protocols = {
  openai_image: {
    decodeRequest,
    render(ctx, task) {
      const entries = imageEntries(task && task.data);
      return { created: task && task.created_at ? task.created_at : undefined, data: entries };
    },
  },
};

export function buildSubmitRequest(ctx) {
  const request = ctx.requestBody || {};
  const editing = ctx.action === "image_edit" || ctx.action === "image_to_image";
  const body = {
    model: upstreamModel(ctx),
    prompt: request.prompt,
    n: request.n === undefined ? 1 : request.n,
    response_format: "url",
  };
  const images = Array.isArray(request.images) ? request.images : [];
  if (images.length === 1) body.image = images[0];
  else if (images.length > 1) body.images = images;
  if (request.mask !== undefined) body.mask = request.mask;
  for (const field of OPTIONAL_FIELDS) {
    if (request[field] !== undefined) body[field] = request[field];
  }
  if (request.output_compression !== undefined) body.output_compression = request.output_compression;
  if (request.watermark !== undefined) body.watermark = request.watermark;

  return {
    method: "POST",
    url: baseURL(ctx) + (editing ? "/v1/images/edits" : "/v1/images/generations"),
    headers: {
      Authorization: "Bearer " + String(ctx.apiKey || ""),
      "Content-Type": "application/json",
      // A synchronous vendor call is disconnected after about two minutes.
      Prefer: "respond-async",
    },
    body,
  };
}

export function parseSubmitResponse(ctx, response) {
  const body = response && response.body;
  if (!body || typeof body !== "object") throw new Error("ZKAI returned an empty image response");
  // Some models may answer synchronously; keep that result inline.
  const entries = imageEntries(body);
  if (entries.length) {
    return {
      taskId: String(body.id || body.task_id || "zkki_sync"),
      taskData: body,
      immediate: { status: "SUCCESS", url: entries[0].url },
    };
  }
  const taskId = body.id ?? body.task_id;
  if (typeof taskId !== "string" || !taskId.trim())
    throw new Error(errorMessage(body) || "ZKAI did not return an image task ID");
  return { taskId, taskData: body, state: { operation: ctx.action } };
}

export function buildQueryRequest(ctx) {
  const operation = (ctx.state && ctx.state.operation) || ctx.action;
  const editing = operation === "image_edit" || operation === "image_to_image";
  return {
    method: "GET",
    url:
      baseURL(ctx) +
      (editing ? "/v1/images/edits/" : "/v1/images/generations/") +
      encodeURIComponent(ctx.taskId),
    headers: { Authorization: "Bearer " + String(ctx.apiKey || "") },
  };
}

export function parseTaskResult(ctx, body) {
  if (!body || typeof body !== "object") return { status: "UNKNOWN" };
  const status = String(body.status || "").toLowerCase();
  if (status === "completed" || status === "succeeded" || status === "success") {
    const entries = imageEntries(body);
    if (!entries.length) return { status: "FAILURE", reason: "ZKAI returned no images" };
    return { status: "SUCCESS", progress: "100%", url: entries[0].url };
  }
  if (status === "failed" || status === "cancelled" || status === "canceled")
    return { status: "FAILURE", reason: errorMessage(body) || "Image generation failed" };
  if (status === "queued" || status === "pending" || status === "submitted") return { status: "QUEUED" };
  if (status === "in_progress" || status === "processing" || status === "running") return { status: "IN_PROGRESS" };
  return { status: "UNKNOWN" };
}

export function extractUsage(ctx) {
  const request = ctx.requestBody || {};
  return { image_count: request.n === undefined ? 1 : request.n };
}

export function extractUsageOnComplete(ctx, result, body) {
  if (!result || result.status !== "SUCCESS") return null;
  const count = imageEntries(body).length;
  return count >= 1 && count <= MAX_IMAGES ? { image_count: count } : null;
}
