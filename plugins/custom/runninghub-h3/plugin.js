const WEBAPP_ID = "2093984226331938818";
const IMAGE_NODES = ["51", "49", "50", "43", "19", "23"];
const AUDIO_NODES = ["48", "14", "15"];
const ASPECT_RATIOS = {
  "1:1": "1:1 (Square)",
  "2:3": "2:3 (Portrait Photo)",
  "3:2": "3:2 (Photo)",
  "3:4": "3:4 (Portrait Standard)",
  "4:3": "4:3 (Standard)",
  "9:16": "9:16 (Portrait Widescreen)",
  "16:9": "16:9 (Widescreen)",
  "21:9": "21:9 (Ultrawide)",
};

export const meta = {
  apiVersion: 1,
  key: "runninghub-h3",
  name: "RunningHub H3",
  icon: "text:RH",
  version: "1.0.0",
  author: { name: "new-api" },
  description: { en: "MiniMax H3 video generation via RunningHub", zh: "通过 RunningHub 工作流生成 MiniMax H3 视频" },
  baseUrl: "https://www.runninghub.cn",
  models: ["runninghub-minimax-h3"],
  fetchMode: "per_task",
  auth: "api_key",
  protocols: ["openai_video"],
  usageSchema: {
    seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
  },
};

function numberField(value, fallback, name, min, max) {
  const number = value === undefined ? fallback : typeof value === "number" || typeof value === "string" ? Number(value) : NaN;
  if (!Number.isFinite(number) || number < min || number > max) throw new Error(name + " is outside the supported range");
  return number;
}

function fileNames(value, max, name) {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > max) throw new Error(name + " must be an array with at most " + max + " files");
  return value.map(function (file) {
    if (typeof file !== "string" || !file.trim() || !/^[A-Za-z0-9_./-]+$/.test(file) || file.includes(".."))
      throw new Error(name + " must contain RunningHub upload fileNames, not URLs or local files");
    return file;
  });
}

function videoRequest(body) {
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  const fields = ["model", "prompt", "seconds", "megapixels", "aspect_ratio", "upscale", "reference_images", "reference_audio", "reference_video"];
  for (const key of Object.keys(body)) {
    if (!fields.includes(key)) throw new Error("Unsupported RunningHub H3 field: " + key);
  }
  if (typeof body.prompt !== "string" || !body.prompt.trim()) throw new Error("prompt is required");
  if (body.prompt.length > 7000) throw new Error("prompt must not exceed 7000 characters");
  // The H3 workflow generates 4–15 seconds. Reject before usage reservation;
  // no raw node overrides can bypass the value used for billing.
  const seconds = numberField(body.seconds, 10, "seconds", 4, 15);
  if (!Number.isInteger(seconds)) throw new Error("seconds must be an integer");
  const aspectRatio = body.aspect_ratio === undefined ? "16:9" : body.aspect_ratio;
  if (typeof aspectRatio !== "string" || !Object.hasOwn(ASPECT_RATIOS, aspectRatio)) throw new Error("Unsupported aspect_ratio");
  const video = body.reference_video === undefined || body.reference_video === "" ? "" : fileNames([body.reference_video], 1, "reference_video")[0];
  return {
    prompt: body.prompt,
    seconds: seconds,
    megapixels: numberField(body.megapixels, 0.2, "megapixels", 0.1, 16),
    aspect_ratio: aspectRatio,
    upscale: numberField(body.upscale, 1, "upscale", 1, 2),
    reference_images: fileNames(body.reference_images, 6, "reference_images"),
    reference_audio: fileNames(body.reference_audio, 3, "reference_audio"),
    // Clear unused nodes so the workflow's example images cannot leak into
    // a caller's generation. RunningHub uses None for optional media inputs.
    reference_video: video,
  };
}

function videoURL(data) {
  if (!data || data.status !== "SUCCESS" || !Array.isArray(data.results)) return "";
  for (const result of data.results) {
    if (result && result.outputType === "mp4" && typeof result.url === "string" && /^https?:\/\//.test(result.url)) return result.url;
  }
  return "";
}

export function buildSubmitRequest(ctx) {
  const request = videoRequest(ctx.requestBody);
  const nodes = [
    { nodeId: "263", fieldName: "text", fieldValue: request.prompt },
    { nodeId: "252", fieldName: "megapixels", fieldValue: String(request.megapixels) },
    { nodeId: "252", fieldName: "aspect_ratio", fieldValue: ASPECT_RATIOS[request.aspect_ratio] },
    { nodeId: "259", fieldName: "value", fieldValue: String(request.seconds) },
    { nodeId: "283", fieldName: "value", fieldValue: String(request.upscale) },
  ];
  for (let i = 0; i < IMAGE_NODES.length; i++) nodes.push({ nodeId: IMAGE_NODES[i], fieldName: "image", fieldValue: request.reference_images[i] || "None" });
  for (let i = 0; i < AUDIO_NODES.length; i++) nodes.push({ nodeId: AUDIO_NODES[i], fieldName: "audio", fieldValue: request.reference_audio[i] || "None" });
  nodes.push({ nodeId: "27", fieldName: "video", fieldValue: request.reference_video || "None" });
  return {
    url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/ai-app/run",
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: { apiKey: ctx.apiKey, webappId: WEBAPP_ID, instanceType: "plus", nodeInfoList: nodes },
  };
}

export function parseSubmitResponse(ctx, response) {
  const body = response.body;
  if (!body || body.code !== 0) throw new Error("RunningHub rejected the submission (code " + String(body && body.code) + ")");
  const id = body.data && body.data.taskId;
  if (typeof id !== "string" || !/^\d+$/.test(id)) throw new Error("RunningHub did not return a valid taskId");
  return {
    taskId: id,
    taskData: { status: body.data.taskStatus || "QUEUED" },
    state: { seconds: videoRequest(ctx.requestBody).seconds },
  };
}

export function buildQueryRequest(ctx) {
  if (typeof ctx.taskId !== "string" || !/^\d+$/.test(ctx.taskId)) throw new Error("Invalid RunningHub taskId");
  return {
    url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/query",
    method: "POST",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey },
    body: { taskId: ctx.taskId },
  };
}

export function parseTaskResult(_ctx, body) {
  if (!body || typeof body !== "object") return { status: "UNKNOWN" };
  if (body.status === "SUCCESS") return videoURL(body) ? { status: "SUCCESS", progress: "100%", url: videoURL(body) } : { status: "UNKNOWN" };
  if (body.status === "FAILED") return { status: "FAILURE", reason: "RunningHub video generation failed (code " + String(body.errorCode || "unknown") + ")" };
  if (body.status === "QUEUED") return { status: "QUEUED" };
  if (body.status === "RUNNING") return { status: "IN_PROGRESS" };
  return { status: "UNKNOWN" };
}

export function extractUsage(ctx) {
  return { seconds: videoRequest(ctx.requestBody).seconds };
}

export function extractUsageOnComplete(task, result) {
  if (!task || !task.state || !result || result.status !== "SUCCESS") return null;
  // taskCostTime is GPU execution time, not output video duration. Retain the
  // submitted duration even when RunningHub reports costs or render timings.
  return { seconds: numberField(task.state.seconds, undefined, "seconds", 4, 15) };
}

export function listArtifacts(task) {
  return task.status === "SUCCESS" && videoURL(task.data) ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}

export function buildContentRequest(ctx) {
  const url = videoURL(ctx.data);
  if (ctx.artifactKey !== "video" || !url) throw new Error("artifact_not_found");
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required; upload reference files to RunningHub first");
      return { kind: "submit", model: ctx.model, action: "video_generation", requestBody: videoRequest(ctx.body.value) };
    },
    render: function (_ctx, task) {
      const output = { object: "video" };
      if (task.status === "SUCCESS") output.video_url = videoURL(task.data);
      if (task.status === "FAILURE") output.error = { code: "video_generation_failed", message: task.fail_reason || "RunningHub video generation failed" };
      return output;
    },
  },
};
