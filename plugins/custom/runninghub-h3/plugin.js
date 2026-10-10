const WORKFLOWS = {
  "runninghub-minimax-h3": {
    id: "2093984226331938818",
    images: ["51", "49", "50", "43", "19", "23"],
    audio: ["48", "14", "15"],
    videos: ["27"],
    promptNode: "263",
    promptField: "text",
    resolutionNode: "252",
    secondsNode: "259",
    aspectRatio: "16:9",
    megapixels: 0.2,
  },
  "minimax-h3-flash": {
    id: "2108950814713798657",
    images: ["172", "173", "139", "167", "137", "171", "186", "188", "187"],
    audio: ["174", "182", "183"],
    videos: ["175", "184", "185"],
    promptNode: "138",
    promptField: "value",
    resolutionNode: "115",
    secondsNode: "132",
    aspectRatio: "9:16",
    megapixels: 1,
    v2: true,
  },
};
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
  version: "1.2.1",
  author: { name: "new-api" },
  description: { en: "MiniMax H3 video generation via RunningHub", zh: "通过 RunningHub 工作流生成 MiniMax H3 视频" },
  baseUrl: "https://www.runninghub.cn",
  models: Object.keys(WORKFLOWS),
  fetchMode: "per_task",
  auth: "api_key",
  routes: [{ method: "POST", path: "/runninghub/v1/uploads", type: "submit", bodyTypes: ["multipart"], decode: "upload", render: "uploaded" }],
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

function videoRequest(body, model) {
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  const modelName = model || body.model || "runninghub-minimax-h3";
  if (!Object.hasOwn(WORKFLOWS, modelName)) throw new Error("Unsupported RunningHub model");
  const workflow = WORKFLOWS[modelName];
  const fields = ["model", "prompt", "seconds", "megapixels", "aspect_ratio", "upscale", "reference_images", "reference_audio", "reference_video"];
  if (workflow.v2) {
    fields.splice(fields.indexOf("upscale"), 1);
    fields.push("reference_videos", "instance_type", "use_personal_queue");
  }
  for (const key of Object.keys(body)) {
    if (!fields.includes(key)) throw new Error("Unsupported RunningHub H3 field: " + key);
  }
  if (typeof body.prompt !== "string" || !body.prompt.trim()) throw new Error("prompt is required");
  // V2 documents no duration ceiling. Use the host's second-unit billing
  // ceiling (MaxTaskDurationSeconds); upstream still validates model limits.
  const seconds = numberField(body.seconds, 10, "seconds", workflow.v2 ? 1 : 4, workflow.v2 ? 3600 : 15);
  if (!Number.isInteger(seconds)) throw new Error("seconds must be an integer");
  const aspectRatio = body.aspect_ratio === undefined ? workflow.aspectRatio : body.aspect_ratio;
  if (typeof aspectRatio !== "string" || !Object.hasOwn(ASPECT_RATIOS, aspectRatio)) throw new Error("Unsupported aspect_ratio");
  const video = body.reference_video === undefined || body.reference_video === "" ? "" : fileNames([body.reference_video], 1, "reference_video")[0];
  const request = {
    model: modelName,
    prompt: body.prompt,
    seconds: seconds,
    megapixels: numberField(body.megapixels, workflow.megapixels, "megapixels", 0.1, 1),
    aspect_ratio: aspectRatio,
    reference_images: fileNames(body.reference_images, workflow.images.length, "reference_images"),
    reference_audio: fileNames(body.reference_audio, 3, "reference_audio"),
    // Clear unused nodes so the workflow's example images cannot leak into
    // a caller's generation. RunningHub uses None for optional media inputs.
    reference_video: video,
  };
  if (!workflow.v2) {
    request.upscale = numberField(body.upscale, 1, "upscale", 1, 2);
    return request;
  }
  if (video && body.reference_videos !== undefined) throw new Error("Use reference_video or reference_videos, not both");
  request.reference_videos = fileNames(body.reference_videos === undefined ? (video ? [video] : []) : body.reference_videos, 3, "reference_videos");
  delete request.reference_video;
  request.instance_type = body.instance_type === undefined ? "default" : body.instance_type;
  if (!["default", "plus", "ultra"].includes(request.instance_type)) throw new Error("Unsupported instance_type");
  request.use_personal_queue = body.use_personal_queue === undefined ? false : body.use_personal_queue;
  if (typeof request.use_personal_queue !== "boolean") throw new Error("use_personal_queue must be a boolean");
  return request;
}

function videoURL(data) {
  if (!data || data.status !== "SUCCESS" || !Array.isArray(data.results)) return "";
  for (const result of data.results) {
    if (result && result.outputType === "mp4" && typeof result.url === "string" && /^https?:\/\//.test(result.url)) return result.url;
  }
  return "";
}

function referenceFile(ctx, value, mediaType) {
  if (!value || !value.startsWith("task_")) return value;
  const task = (ctx.originTasks || []).find(function (candidate) {
    return candidate.taskId === value;
  });
  if (!task || task.action !== "material_upload" || task.status !== "SUCCESS" || !task.data || task.data.mediaType !== mediaType)
    throw new Error("Reference must be a successful RunningHub " + mediaType + " upload");
  const fileName = fileNames([task.data.fileName], 1, "reference")[0];
  // Bind to the actual credential as well as the channel: multi-key channels
  // and credential rotation must never submit another account's fileName.
  const tag = utils.hmacSHA256(ctx.baseUrl.replace(/\/+$/, "") + ":" + fileName, ctx.apiKey);
  if (task.data.credentialTag !== tag) throw new Error("Upload credential changed; upload the reference again using this channel");
  return fileName;
}

export function buildSubmitRequest(ctx) {
  if (ctx.action === "material_upload") {
    return {
      url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/upload",
      method: "POST",
      bodyType: "multipart",
      parts: [
        { name: "apiKey", value: ctx.apiKey },
        { name: "fileType", value: "input" },
        { name: "file", fileRef: ctx.requestBody.fileRef, filename: ctx.requestBody.filename },
      ],
    };
  }
  const request = videoRequest(ctx.requestBody, ctx.upstreamModel || ctx.model);
  const workflow = WORKFLOWS[request.model];
  const nodes = [
    { nodeId: workflow.promptNode, fieldName: workflow.promptField, fieldValue: request.prompt },
    { nodeId: workflow.resolutionNode, fieldName: "megapixels", fieldValue: String(request.megapixels) },
    { nodeId: workflow.resolutionNode, fieldName: "aspect_ratio", fieldValue: ASPECT_RATIOS[request.aspect_ratio] },
    { nodeId: workflow.secondsNode, fieldName: "value", fieldValue: String(request.seconds) },
  ];
  if (!workflow.v2) nodes.push({ nodeId: "283", fieldName: "value", fieldValue: String(request.upscale) });
  for (let i = 0; i < workflow.images.length; i++)
    nodes.push({ nodeId: workflow.images[i], fieldName: "image", fieldValue: referenceFile(ctx, request.reference_images[i], "image") || "None" });
  for (let i = 0; i < workflow.audio.length; i++)
    nodes.push({ nodeId: workflow.audio[i], fieldName: "audio", fieldValue: referenceFile(ctx, request.reference_audio[i], "audio") || "None" });
  const videos = workflow.v2 ? request.reference_videos : [request.reference_video];
  for (let i = 0; i < workflow.videos.length; i++)
    nodes.push({ nodeId: workflow.videos[i], fieldName: "video", fieldValue: referenceFile(ctx, videos[i], "video") || "None" });
  if (workflow.v2) {
    return {
      url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/run/ai-app/" + workflow.id,
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey },
      body: { nodeInfoList: nodes, instanceType: request.instance_type, usePersonalQueue: request.use_personal_queue },
    };
  }
  return {
    url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/ai-app/run",
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: { apiKey: ctx.apiKey, webappId: workflow.id, instanceType: "plus", nodeInfoList: nodes },
  };
}

export function parseSubmitResponse(ctx, response) {
  const body = response.body;
  if (ctx.action === "material_upload") {
    if (!body || body.code !== 0) throw new Error("RunningHub rejected the upload (code " + String(body && body.code) + ")");
    const fileName = fileNames([body.data && body.data.fileName], 1, "upload result")[0];
    return {
      taskId: ctx.publicTaskId,
      taskData: {
        fileName: fileName,
        filename: ctx.requestBody.filename,
        mediaType: ctx.requestBody.mediaType,
        credentialTag: utils.hmacSHA256(ctx.baseUrl.replace(/\/+$/, "") + ":" + fileName, ctx.apiKey),
      },
      state: { seconds: 0 },
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  const request = videoRequest(ctx.requestBody, ctx.upstreamModel || ctx.model);
  const workflow = WORKFLOWS[request.model];
  if (
    !body ||
    (!workflow.v2 && body.code !== 0) ||
    (workflow.v2 && (body.errorCode || body.status === "FAILED" || (body.code !== undefined && body.code !== 0)))
  )
    throw new Error("RunningHub rejected the submission");
  const id = workflow.v2 ? body.taskId : body.data && body.data.taskId;
  if (typeof id !== "string" || !/^\d+$/.test(id)) throw new Error("RunningHub did not return a valid taskId");
  return {
    taskId: id,
    taskData: workflow.v2 ? body : { status: body.data.taskStatus || "QUEUED" },
    state: { seconds: request.seconds },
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
  if (ctx.action === "material_upload") return { seconds: 0 };
  return { seconds: videoRequest(ctx.requestBody, ctx.upstreamModel || ctx.model).seconds };
}

export function extractUsageOnComplete(task, result) {
  if (!task || !task.state || !result || result.status !== "SUCCESS") return null;
  if (task.action === "material_upload") return { seconds: 0 };
  // taskCostTime is GPU execution time, not output video duration. Retain the
  // submitted duration even when RunningHub reports costs or render timings.
  const workflow = WORKFLOWS[task.upstreamModel || task.model];
  return { seconds: numberField(task.state.seconds, undefined, "seconds", workflow && workflow.v2 ? 1 : 4, workflow && workflow.v2 ? 3600 : 15) };
}

export function listArtifacts(task) {
  return task.status === "SUCCESS" && videoURL(task.data) ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}

export function buildContentRequest(ctx) {
  const url = videoURL(ctx.data);
  if (ctx.artifactKey !== "video" || !url) throw new Error("artifact_not_found");
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

export const native = {
  upload: function (ctx) {
    if (!ctx.body || ctx.body.kind !== "multipart") throw new Error("Upload requires multipart/form-data");
    const fields = ctx.body.fields;
    if (!fields.model || fields.model.length !== 1 || !Object.hasOwn(WORKFLOWS, fields.model[0])) throw new Error("model must be a supported RunningHub model");
    for (const field of Object.keys(fields)) {
      if (field !== "model") throw new Error("Unsupported upload field: " + field);
    }
    const files = ctx.body.files;
    if (files.length !== 1 || files[0].field !== "file" || files[0].size <= 0) throw new Error("Upload exactly one non-empty file in the file field");
    const file = files[0];
    let mediaType = (file.mimeType || "").split("/")[0];
    if (!file.mimeType || file.mimeType === "application/octet-stream" || file.mimeType === "application/ogg") {
      const extension = file.filename.split(".").pop().toLowerCase();
      const extensions = {
        jpg: "image",
        jpeg: "image",
        png: "image",
        webp: "image",
        gif: "image",
        mp3: "audio",
        wav: "audio",
        aac: "audio",
        m4a: "audio",
        ogg: "audio",
        flac: "audio",
        mp4: "video",
        mov: "video",
        webm: "video",
      };
      mediaType = extensions[extension];
    }
    if (!["image", "audio", "video"].includes(mediaType)) throw new Error("Upload an image, audio or video file");
    return {
      kind: "submit",
      model: fields.model[0],
      action: "material_upload",
      requestBody: { fileRef: file.ref, filename: file.filename, mediaType: mediaType },
    };
  },
  uploaded: function (_ctx, task) {
    return { id: task.task_id, object: "runninghub.upload", filename: task.data.filename, media_type: task.data.mediaType };
  },
};

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required; upload reference files first");
      const request = videoRequest(ctx.body.value, ctx.upstreamModel || ctx.model);
      const references = request.reference_images.concat(
        request.reference_audio,
        request.reference_videos || (request.reference_video ? [request.reference_video] : [])
      );
      return {
        kind: "submit",
        model: ctx.model,
        action: "video_generation",
        requestBody: request,
        originTaskIds: references.filter(function (reference) {
          return reference.startsWith("task_");
        }),
      };
    },
    render: function (_ctx, task) {
      const output = { object: "video" };
      if (task.status === "SUCCESS") output.video_url = videoURL(task.data);
      if (task.status === "FAILURE") output.error = { code: "video_generation_failed", message: task.fail_reason || "RunningHub video generation failed" };
      return output;
    },
  },
};
