// API graph exported from workflow 2115734062940909570. Reference nodes are added per request.
const H3_GRAPH = {
  "115": {"inputs": {"aspect_ratio": "16:9 (Widescreen)", "megapixels": 1, "multiple": 32}, "class_type": "ResolutionSelector"},
  "119": {"inputs": {"vae_name": "minimax_h3_video_vae_fp16.safetensors"}, "class_type": "VAELoader"},
  "120": {"inputs": {"vae_name": "minimax_h3_audio_vae_fp32.safetensors"}, "class_type": "VAELoader"},
  "121": {"inputs": {"samples": ["125", 0], "vae": ["120", 0]}, "class_type": "VAEDecodeAudio"},
  "122": {"inputs": {"samples": ["125", 0], "vae": ["119", 0]}, "class_type": "VAEDecode"},
  "123": {"inputs": {"sampler_name": "euler"}, "class_type": "KSamplerSelect"},
  "124": {"inputs": {"scheduler": "simple", "steps": 8, "denoise": 1, "model": ["146", 0]}, "class_type": "BasicScheduler"},
  "125": {"inputs": {"noise": ["129", 0], "guider": ["126", 0], "sampler": ["123", 0], "sigmas": ["149", 0], "latent_image": ["136", 1]}, "class_type": "SamplerCustomAdvanced"},
  "126": {"inputs": {"model": ["146", 0], "conditioning": ["136", 0]}, "class_type": "BasicGuider"},
  "127": {"inputs": {"unet_name": "singularityV2X10eros_prism.safetensors", "weight_dtype": "default"}, "class_type": "UNETLoader"},
  "128": {"inputs": {"clip_name": "qwen3vl_32b_h3_ultra_uncensored_heretic_int8_convrot.safetensors", "type": "minimax", "device": "default"}, "class_type": "CLIPLoader"},
  "129": {"inputs": {"noise_seed": 471523005978424}, "class_type": "RandomNoise"},
  "130": {"inputs": {"fps": 24, "bit_depth": 8, "color_space": "sRGB", "codec": "none", "images": ["122", 0], "audio": ["121", 0]}, "class_type": "CreateVideo"},
  "131": {"inputs": {"expression": "max(5, round(a * 24)) + (5 - (max(5, round(a * 24)) % 17)) % 17", "values.a": ["132", 0]}, "class_type": "ComfyMathExpression"},
  "132": {"inputs": {"value": 10}, "class_type": "PrimitiveFloat"},
  "136": {"inputs": {"prompt": ["138", 0], "width": ["115", 0], "height": ["115", 1], "length": ["131", 1], "ref_image_size": "match", "clip": ["128", 0], "vae": ["119", 0], "audio_vae": ["120", 0]}, "class_type": "MiniMaxH3ReferenceToVideo"},
  "138": {"inputs": {"value": ""}, "class_type": "PrimitiveStringMultiline"},
  "145": {"inputs": {"filename_prefix": "video/ComfyUI", "format": "auto", "format.codec": "auto", "codec": "auto", "fw_video_preview": "", "video-preview": "", "video": ["130", 0]}, "class_type": "SaveVideo"},
  "146": {"inputs": {"selection": "sol-attn", "selection.tau": 1, "start_percent": 0.2, "end_percent": 1, "dense_blocks": "", "min_tokens": 12288, "extra_tokens": 256, "sink_conditioning": "exact_kv_and_rows", "verbose": false, "model": ["147", 0]}, "class_type": "BlockSparseAttention"},
  "147": {"inputs": {"attention": "comfy kitchen attention", "model": ["148", 0]}, "class_type": "ModelAttentionBackend"},
  "148": {"inputs": {"lora_name": "minimax_h3_ref2v_turbo_8step_v1.1_768p_comfyui_bf16.safetensors", "strength_model": 1, "model": ["127", 0]}, "class_type": "LoraLoaderModelOnly"},
  "149": {"inputs": {"steps": 3, "start_at_sigma": 0.65, "end_at_sigma": 0, "spacing": "linear", "sigmas": ["124", 0]}, "class_type": "ExtendIntermediateSigmas"}
};

// H3pika workflow 2121984535545368578, with example media and prompt removed.
const FLASH_GRAPH = {
  "36": {"inputs": {"vae_name": "minimax_h3_video_vae_fp16.safetensors"}, "class_type": "VAELoader"},
  "37": {"inputs": {"vae_name": "minimax_h3_audio_vae_fp32.safetensors"}, "class_type": "VAELoader"},
  "38": {"inputs": {"clip_name": "qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors", "type": "minimax", "device": "default"}, "class_type": "CLIPLoader"},
  "147": {"inputs": {"sigmas": "1.0, 0.972973, 0.923077, 0.8, 0.685714, 0.571429, 0.333333, 0.166667, 0.0"}, "class_type": "ManualSigmas"},
  "223": {"inputs": {"model": ["9310", 0], "conditioning": ["265", 0]}, "class_type": "BasicGuider"},
  "226": {"inputs": {"noise": ["256", 0], "guider": ["223", 0], "sampler": ["255", 0], "sigmas": ["147", 0], "latent_image": ["265", 1]}, "class_type": "SamplerCustomAdvanced"},
  "253": {"inputs": {"samples": ["226", 0], "vae": ["36", 0]}, "class_type": "VAEDecode"},
  "254": {"inputs": {"samples": ["226", 0], "vae": ["37", 0]}, "class_type": "VAEDecodeAudio"},
  "255": {"inputs": {"sampler_name": "lcm"}, "class_type": "KSamplerSelect"},
  "256": {"inputs": {"noise_seed": 946820207569900}, "class_type": "RandomNoise"},
  "264": {"inputs": {"images": ["253", 0], "audio": ["254", 0], "frame_rate": 24, "loop_count": 0, "filename_prefix": "video/api/h3_pika", "format": "video/h264-mp4", "pix_fmt": "yuv420p", "crf": 19, "save_metadata": true, "trim_to_audio": false, "pingpong": false, "save_output": true}, "class_type": "VHS_VideoCombine"},
  "265": {"inputs": {"prompt": "", "width": 480, "height": 864, "length": 124, "ref_image_size": "max", "clip": ["38", 0], "vae": ["36", 0], "audio_vae": ["37", 0]}, "class_type": "MiniMaxH3ReferenceToVideo"},
  "9300": {"inputs": {"attention": "comfy kitchen attention", "model": ["9313", 0]}, "class_type": "ModelAttentionBackend"},
  "9310": {"inputs": {"lora_name": "pika_h3_flex_ref2va_comfy_bf16.safetensors", "strength_model": 1, "model": ["9312", 0]}, "class_type": "LoraLoaderModelOnly"},
  "9312": {"inputs": {"lora_name": "MysticXXX_MMH3-V5.1.safetensors", "strength_model": 0.5, "model": ["9300", 0]}, "class_type": "LoraLoaderModelOnly"},
  "9313": {"inputs": {"unet_name": "Cobijada_H3_Hybrid_Uncensored_pruned_hybrid_int8_convrot_pruned.safetensors", "weight_dtype": "default"}, "class_type": "UNETLoader"},
};

// The second exported workflow, with optional references added per request.
const NSFW_GRAPH = JSON.parse(JSON.stringify(H3_GRAPH));
delete NSFW_GRAPH["146"];
delete NSFW_GRAPH["148"];
NSFW_GRAPH["124"].inputs.model = ["147", 0];
NSFW_GRAPH["125"].inputs.sigmas = ["124", 0];
NSFW_GRAPH["126"].inputs.model = ["147", 0];
NSFW_GRAPH["130"].inputs.chroma_subsampling = "auto";
NSFW_GRAPH["136"].inputs.ref_image_size = "max";
NSFW_GRAPH["147"].inputs.model = ["150", 0];
delete NSFW_GRAPH["149"];
NSFW_GRAPH["150"] = {"inputs": {"lora_name": "MysticXXX_MMH3-V5-ref2va.safetensors", "strength_model": 0.5, "model": ["127", 0]}, "class_type": "LoraLoaderModelOnly"};

// RunningHub workflow 2125630182009696258, with example media and prompt removed.
const SINGULARITY_PIKA_GRAPH = JSON.parse(JSON.stringify(H3_GRAPH));
for (const id of ["124", "127", "148", "149"]) delete SINGULARITY_PIKA_GRAPH[id];
SINGULARITY_PIKA_GRAPH["123"].inputs.sampler_name = "lcm";
SINGULARITY_PIKA_GRAPH["125"].inputs.sigmas = ["158", 0];
SINGULARITY_PIKA_GRAPH["130"].inputs.chroma_subsampling = "auto";
delete SINGULARITY_PIKA_GRAPH["145"].inputs.fw_video_preview;
delete SINGULARITY_PIKA_GRAPH["145"].inputs["video-preview"];
SINGULARITY_PIKA_GRAPH["146"] = {"class_type": "SolAttnPatch", "inputs": {"model": ["147", 0], "tau": 1.3, "start_percent": 0.2, "end_percent": 0.9, "min_tokens": 4096, "int8_qk": true, "sink_conditioning": "exact_kv_and_rows", "morton": false, "morton_curve": "2d_frame", "int8_pv": true, "verbose": false, "use_tma": false, "dense_blocks": ""}};
SINGULARITY_PIKA_GRAPH["147"].inputs.model = ["155", 0];
SINGULARITY_PIKA_GRAPH["153"] = {"class_type": "LoraLoaderModelOnly", "inputs": {"lora_name": "pika_h3_flex_ref2va_comfy_bf16.safetensors", "strength_model": 1, "model": ["156", 0]}};
SINGULARITY_PIKA_GRAPH["155"] = {"class_type": "LoraLoaderModelOnly", "inputs": {"lora_name": "MysticXXX_MMH3-V5.1.safetensors", "strength_model": 0.5, "model": ["153", 0]}};
SINGULARITY_PIKA_GRAPH["156"] = {"class_type": "UNETLoader", "inputs": {"unet_name": "Minimax-h3_Singularity_ref2va_v1.3_int8.safetensors", "weight_dtype": "default"}};
SINGULARITY_PIKA_GRAPH["158"] = {"class_type": "ManualSigmas", "inputs": {"sigmas": "1.0, 0.972973, 0.923077, 0.8, 0.685714, 0.571429, 0.333333, 0.166667, 0.0"}};

const WORKFLOWS = {
  "h3": { id: "2122337108617953281", images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: "flash" },
  "h3-nsfw": { id: "2122320220512944129", images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: "nsfw" },
  "h3-singularity-pika": { id: "2125630182009696258", images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: "singularity-pika" },
  "h3-domestic-nsfw": { id: "2115734062940909570", images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: "nsfw" },
  "h3-pika": { id: "2115734062940909570", images: Array(9), audio: Array(3), videos: Array(3), aspectRatio: "16:9", resolution: "480", v2: true, graph: "flash" },
  "minimax-h3-standard": {
    id: "2110357037929558018",
    images: ["51", "49", "50", "43", "19", "23"],
    audio: ["48", "14", "15"],
    videos: ["27"],
    promptNode: "263",
    promptField: "text",
    resolutionNode: "252",
    secondsNode: "259",
    aspectRatio: "16:9",
    resolution: "480",
    apiV2: true,
    schedulerNode: "261",
    scheduler: "simple",
    steps: 12,
    instanceType: "plus",
  },
  // Same workflow as minimax-h3-standard. The distinct name exists so a
  // channel can serve one variant whose prompt is rewritten by the channel's
  // task prompt optimizer and one that forwards the caller's wording verbatim;
  // a shared model name would apply the optimizer to both. The name cannot be
  // "minimax-h3": plugin model names are compared case-insensitively, and the
  // built-in hailuo plugin already declares MiniMax-H3.
  "minimax-h3-optimized": {
    id: "2110357037929558018",
    images: ["51", "49", "50", "43", "19", "23"],
    audio: ["48", "14", "15"],
    videos: ["27"],
    promptNode: "263",
    promptField: "text",
    resolutionNode: "252",
    secondsNode: "259",
    aspectRatio: "16:9",
    resolution: "480",
    apiV2: true,
    schedulerNode: "261",
    scheduler: "simple",
    steps: 12,
    instanceType: "plus",
  },
  "minimax-h3-flash": {
    id: "2121984535545368578",
    images: Array(9),
    audio: Array(3),
    videos: Array(3),
    aspectRatio: "9:16",
    resolution: "480",
    v2: true,
    graph: "flash",
  },
};
// A separate routing identity lets the channel optimizer target only this variant.
WORKFLOWS["h3-opt"] = WORKFLOWS["h3"];
WORKFLOWS["h3-nsfw-opt"] = WORKFLOWS["h3-nsfw"];
WORKFLOWS["h3-pika-opt"] = WORKFLOWS["h3-pika"];
WORKFLOWS["minimax-h3-flash-optimized"] = WORKFLOWS["minimax-h3-flash"];
const ASPECT_RATIOS = {
  "9:16": "9:16 (Portrait Widescreen)",
  "16:9": "16:9 (Widescreen)",
};
const ASSET_TTL_SECONDS = 86400;
const ASSET_LIMITS = { image: 30, audio: 15, video: 50 };
const OUTPUT_MEGAPIXELS = 0.4;

export const meta = {
  apiVersion: 1,
  key: "runninghub-h3",
  name: "MiniMax H3",
  icon: "text:H3",
  version: "1.10.10",
  author: { name: "new-api" },
  description: { en: "MiniMax H3 video generation", zh: "生成 MiniMax H3 视频" },
  baseUrl: "https://www.runninghub.cn",
  models: Object.keys(WORKFLOWS),
  fetchMode: "per_task",
  auth: "api_key",
  routes: [{ method: "POST", path: "/runninghub/v1/h3/assets", type: "submit", bodyTypes: ["multipart"], decode: "upload", render: "uploaded" }],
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

function isAssetID(value) {
  return typeof value === "string" && /^task_[A-Za-z0-9]{1,64}$/.test(value);
}

function isMediaURL(value) {
  return typeof value === "string" && value.length <= 2048 && /^https?:\/\/\S+$/.test(value);
}

function mediaURLs(value, max, name) {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > max) throw new Error(name + " must be an array with at most " + max + " URLs");
  return value.map(function (url) {
    if (typeof url !== "string") throw new Error(name + " must contain public http(s) URLs or uploaded asset IDs");
    const trimmed = url.trim();
    if (!isMediaURL(trimmed) && !isAssetID(trimmed)) throw new Error(name + " must contain public http(s) URLs or uploaded asset IDs");
    return trimmed;
  });
}

function assetCredential(ctx) {
  return utils.hmacSHA256(ctx.baseUrl.replace(/\/+$/, ""), ctx.apiKey);
}

function resolveAsset(ctx, value, type) {
  if (!isAssetID(value)) return value;
  const asset = (ctx.originTasks || []).find(function (task) { return task.taskId === value; });
  if (!asset || asset.status !== "SUCCESS" || asset.action !== "material_upload" || !asset.data || asset.data.type !== type)
    throw new Error("Reference must be a successful RunningHub " + type + " upload");
  if (asset.data.expiresAt <= Date.now()) throw new Error("RunningHub asset expired; upload it again");
  if (asset.data.credential !== assetCredential(ctx)) throw new Error("RunningHub upload credential changed; upload the asset again");
  return asset.data.fileName;
}

function driverVideoRequest(ctx) {
  const { runninghub_image_assets: images, runninghub_original_prompt: originalPrompt, ...body } = ctx.requestBody;
  if (images) body.reference_images = images;
  if (ctx.model === "h3-pika-opt" && (typeof originalPrompt !== "string" || body.prompt === originalPrompt))
    throw new Error("Prompt optimization failed");
  return videoRequest(body, ctx.upstreamModel || ctx.model);
}

// H3 native clients send the prompt and media inside a `content` array with
// `duration` and `ratio`. Only reference roles map onto these workflows; frame
// roles would silently become references, so they are rejected by name.
function nativeContent(content) {
  if (!Array.isArray(content) || content.length === 0) throw new Error("content must be a non-empty array");
  const texts = [];
  const images = [];
  const audios = [];
  const videos = [];
  for (const item of content) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("content items must be objects");
    const role = item.role === undefined ? "" : item.role;
    if (typeof role !== "string") throw new Error("content role must be a string");
    if (item.type === "text") {
      if (typeof item.text !== "string" || !item.text.trim()) throw new Error("content text must not be empty");
      texts.push(item.text);
      continue;
    }
    let field;
    let expectedRole;
    let urls;
    if (item.type === "image_url") {
      field = "image_url";
      expectedRole = "reference_image";
      urls = images;
    } else if (item.type === "video_url") {
      field = "video_url";
      expectedRole = "reference_video";
      urls = videos;
    } else if (item.type === "audio_url") {
      field = "audio_url";
      expectedRole = "reference_audio";
      urls = audios;
    } else {
      throw new Error("Unsupported content type: " + String(item.type));
    }
    if (role !== "" && role !== expectedRole) throw new Error("content " + item.type + " role must be " + expectedRole);
    const media = item[field];
    if (!media || typeof media !== "object" || typeof media.url !== "string") throw new Error("content " + item.type + " must contain url");
    urls.push(media.url);
  }
  return { prompt: texts.join("\n"), images: images, audios: audios, videos: videos };
}

// Preserve the older 768P input while running every workflow in 480P mode.
function videoResolution(value) {
  const resolution = typeof value === "string" ? value.trim().replace(/[Pp]$/, "") : value;
  if (!["480", "768"].includes(resolution)) {
    if (resolution === "1080") throw new Error("resolution 1080P is not supported by these workflows; use 480P or 768P");
    throw new Error("resolution must be 480 or 768");
  }
  return "480";
}

// The unified document carries reference media and frame hints under
// `metadata`, uses `size` for resolution and `images` for reference images.
// These workflows only run reference media (no first/last-frame nodes), so
// frame hints are rejected by name instead of being silently dropped.
function documentMetadata(body) {
  const metadata = body.metadata;
  if (metadata === undefined) return {};
  if (!metadata || typeof metadata !== "object" || Array.isArray(metadata)) throw new Error("metadata must be an object");
  if (metadata.first_frame_image !== undefined || metadata.last_frame_image !== undefined)
    throw new Error("first and last frame images are not supported by these workflows; use reference images, video, or audio");
  for (const key of Object.keys(metadata)) {
    if (!["reference_video", "reference_audio"].includes(key)) throw new Error("Unsupported H3 metadata field: " + key);
  }
  return metadata;
}

function videoRequest(body, model) {
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  const modelName = model || body.model || "minimax-h3-standard";
  if (!Object.hasOwn(WORKFLOWS, modelName)) throw new Error("Unsupported H3 model");
  const workflow = WORKFLOWS[modelName];
  const fields = ["model", "prompt", "seconds", "duration", "resolution", "aspect_ratio", "ratio", "content", "reference_images", "reference_audio", "reference_video", "size", "images", "metadata"];
  if (workflow.v2) {
    fields.push("reference_videos");
  }
  for (const key of Object.keys(body)) {
    if (!fields.includes(key)) throw new Error("Unsupported H3 field: " + key);
  }
  // Unified-document aliases: size -> resolution, images -> reference_images,
  // metadata.reference_video/reference_audio -> reference fields. Same-meaning
  // fields must not be mixed across the two styles.
  const metadata = documentMetadata(body);
  if (body.size !== undefined && body.resolution !== undefined) throw new Error("Use size or resolution, not both");
  if (body.images !== undefined && body.reference_images !== undefined) throw new Error("Use images or reference_images, not both");
  if (metadata.reference_video !== undefined && body.reference_video !== undefined) throw new Error("Use metadata.reference_video or reference_video, not both");
  if (metadata.reference_audio !== undefined && body.reference_audio !== undefined) throw new Error("Use metadata.reference_audio or reference_audio, not both");
  const content = body.content === undefined ? null : nativeContent(body.content);
  if (content) {
    for (const key of ["reference_images", "images", "reference_audio", "reference_video", "reference_videos", "metadata"]) {
      if (body[key] !== undefined) throw new Error("Use content or " + key + ", not both");
    }
    if (content.prompt && body.prompt !== undefined && String(body.prompt).trim() !== content.prompt.trim())
      throw new Error("Use prompt or content text, not both");
    if (!workflow.v2 && content.videos.length > 1) throw new Error("This model accepts one reference video");
  }
  const prompt = content && content.prompt ? content.prompt : body.prompt;
  if (typeof prompt !== "string" || !prompt.trim()) throw new Error("prompt is required");
  // Both workflows support 4–15 seconds; validate before usage reservation.
  if (body.seconds !== undefined && body.duration !== undefined && Number(body.seconds) !== Number(body.duration))
    throw new Error("Use seconds or duration, not both");
  const seconds = numberField(body.seconds === undefined ? body.duration : body.seconds, 10, "seconds", 4, 15);
  if (!Number.isInteger(seconds)) throw new Error("seconds must be an integer");
  if (body.aspect_ratio !== undefined && body.ratio !== undefined && body.aspect_ratio !== body.ratio)
    throw new Error("Use aspect_ratio or ratio, not both");
  const aspectRatio = body.aspect_ratio !== undefined ? body.aspect_ratio : body.ratio === undefined ? workflow.aspectRatio : body.ratio;
  if (typeof aspectRatio !== "string" || !Object.hasOwn(ASPECT_RATIOS, aspectRatio)) throw new Error("aspect_ratio must be 16:9 or 9:16");
  // Flat reference_video is a single URL; metadata.reference_video is an array.
  // Normalize both into one list while enforcing each workflow's video limit.
  const videoList = metadata.reference_video !== undefined
    ? mediaURLs(metadata.reference_video, workflow.videos.length, "metadata.reference_video")
    : body.reference_video === undefined || body.reference_video === ""
      ? []
      : mediaURLs([body.reference_video], 1, "reference_video");
  const referenceImages = content ? content.images : body.images !== undefined ? body.images : body.reference_images;
  const referenceAudio = content ? content.audios : body.reference_audio !== undefined ? body.reference_audio : metadata.reference_audio;
  const request = {
    model: modelName,
    prompt: prompt,
    seconds: seconds,
    resolution: videoResolution(body.resolution === undefined ? body.size === undefined ? workflow.resolution : body.size : body.resolution),
    aspect_ratio: aspectRatio,
    reference_images: mediaURLs(referenceImages, workflow.images.length, "reference_images"),
    reference_audio: mediaURLs(referenceAudio, 3, "reference_audio"),
    // Clear unused nodes so the workflow's example images cannot leak into
    // a caller's generation. RunningHub uses None for optional media inputs.
    reference_video: videoList[0] || "",
  };
  if (!workflow.v2) {
    if (content && content.videos.length) request.reference_video = mediaURLs(content.videos, 1, "reference_video")[0];
    return request;
  }
  if (videoList.length && body.reference_videos !== undefined) throw new Error("Use reference_video or reference_videos, not both");
  request.reference_videos = content && content.videos.length
    ? mediaURLs(content.videos, 3, "reference_videos")
    : mediaURLs(body.reference_videos === undefined ? videoList : body.reference_videos, 3, "reference_videos");
  delete request.reference_video;
  return request;
}

function videoURL(data) {
  if (!data || data.status !== "SUCCESS" || !Array.isArray(data.results)) return "";
  for (const result of data.results) {
    if (result && result.outputType === "mp4" && typeof result.url === "string" && /^https?:\/\//.test(result.url)) return result.url;
  }
  return "";
}

function submitFailureMessage(body) {
  if (!body || typeof body !== "object") return "Video submission failed";
  const code = body.errorCode === undefined ? body.code : body.errorCode;
  const message = body.errorMessage || body.message || body.msg;
  const details = [];
  if (code !== undefined && code !== null && code !== "" && code !== 0) details.push("code " + String(code));
  if (typeof message === "string" && message.trim()) details.push(message.trim().replace(/\s+/g, " "));
  return details.length ? "Video submission failed: " + details.join(" - ") : "Video submission failed";
}

export function buildSubmitRequest(ctx) {
  if (ctx.action === "material_upload") {
    return {
      url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/media/upload/binary",
      method: "POST",
      headers: { Authorization: "Bearer " + ctx.apiKey },
      bodyType: "multipart",
      parts: [{ name: "file", fileRef: ctx.requestBody.fileRef, filename: ctx.requestBody.filename }],
    };
  }
  const request = driverVideoRequest(ctx);
  request.reference_images = request.reference_images.map(value => resolveAsset(ctx, value, "image"));
  request.reference_audio = request.reference_audio.map(value => resolveAsset(ctx, value, "audio"));
  if (request.reference_videos) request.reference_videos = request.reference_videos.map(value => resolveAsset(ctx, value, "video"));
  else request.reference_video = resolveAsset(ctx, request.reference_video, "video");
  const workflow = WORKFLOWS[request.model];
  if (workflow.graph) {
    const base = workflow.graph === "flash" ? FLASH_GRAPH : workflow.graph === "nsfw" ? NSFW_GRAPH : workflow.graph === "singularity-pika" ? SINGULARITY_PIKA_GRAPH : H3_GRAPH;
    const graph = JSON.parse(JSON.stringify(base));
    if (workflow.graph === "nsfw" || workflow.graph === "singularity-pika") graph["129"].inputs.noise_seed = Math.floor(Math.random() * 1125899906842624);
    let nodes;
    let referenceNode = "136";
    if (workflow.graph === "flash") {
      const portrait = request.aspect_ratio === "9:16";
      referenceNode = "265";
      graph["256"].inputs.noise_seed = Math.floor(Math.random() * 1125899906842624);
      nodes = [
        { nodeId: referenceNode, fieldName: "prompt", fieldValue: request.prompt },
        { nodeId: referenceNode, fieldName: "width", fieldValue: portrait ? 480 : 864 },
        { nodeId: referenceNode, fieldName: "height", fieldValue: portrait ? 864 : 480 },
        { nodeId: referenceNode, fieldName: "length", fieldValue: 5 + Math.ceil((request.seconds * 24 - 5) / 17) * 17 },
      ];
    } else {
      nodes = [
        { nodeId: "138", fieldName: "value", fieldValue: request.prompt },
        { nodeId: "115", fieldName: "megapixels", fieldValue: OUTPUT_MEGAPIXELS },
        { nodeId: "115", fieldName: "aspect_ratio", fieldValue: ASPECT_RATIOS[request.aspect_ratio] },
        { nodeId: "132", fieldName: "value", fieldValue: request.seconds },
      ];
    }
    for (let i = 0; i < request.reference_images.length; i++) {
      const id = String(200 + i);
      graph[id] = { class_type: "LoadImage", inputs: { image: "" } };
      graph[referenceNode].inputs["ref_images.ref_image_" + i] = [id, 0];
      nodes.push({ nodeId: id, fieldName: "image", fieldValue: request.reference_images[i] });
    }
    for (let i = 0; i < request.reference_videos.length; i++) {
      const id = String(220 + i * 2);
      const frames = String(221 + i * 2);
      graph[id] = { class_type: "LoadVideo", inputs: { file: "" } };
      graph[frames] = { class_type: "GetVideoComponents", inputs: { video: [id, 0] } };
      graph[referenceNode].inputs["ref_videos.ref_video_" + i] = [frames, 0];
      nodes.push({ nodeId: id, fieldName: "file", fieldValue: request.reference_videos[i] });
    }
    for (let i = 0; i < request.reference_audio.length; i++) {
      const id = String(240 + i);
      graph[id] = { class_type: "LoadAudio", inputs: { audio: "" } };
      graph[referenceNode].inputs["ref_audios.ref_audio_" + i] = [id, 0];
      nodes.push({ nodeId: id, fieldName: "audio", fieldValue: request.reference_audio[i] });
    }
    return {
      url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/create",
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: { apiKey: ctx.apiKey, workflowId: workflow.id, workflow: JSON.stringify(graph), nodeInfoList: nodes, instanceType: "default" },
    };
  }
  const nodes = [
    { nodeId: workflow.promptNode, fieldName: workflow.promptField, fieldValue: request.prompt },
    { nodeId: workflow.resolutionNode, fieldName: "megapixels", fieldValue: String(OUTPUT_MEGAPIXELS) },
    { nodeId: workflow.resolutionNode, fieldName: "aspect_ratio", fieldValue: ASPECT_RATIOS[request.aspect_ratio] },
    { nodeId: workflow.secondsNode, fieldName: "value", fieldValue: String(request.seconds) },
  ];
  if (workflow.schedulerNode) {
    nodes.push({ nodeId: workflow.schedulerNode, fieldName: "scheduler", fieldValue: workflow.scheduler });
    nodes.push({ nodeId: workflow.schedulerNode, fieldName: "steps", fieldValue: String(workflow.steps) });
  }
  for (let i = 0; i < workflow.images.length; i++)
    nodes.push({ nodeId: workflow.images[i], fieldName: "image", fieldValue: request.reference_images[i] || "None" });
  for (let i = 0; i < workflow.audio.length; i++)
    nodes.push({ nodeId: workflow.audio[i], fieldName: "audio", fieldValue: request.reference_audio[i] || "None" });
  const videos = workflow.v2 ? request.reference_videos : [request.reference_video];
  for (let i = 0; i < workflow.videos.length; i++)
    nodes.push({ nodeId: workflow.videos[i], fieldName: "video", fieldValue: videos[i] || "None" });
  if (workflow.apiV2 || workflow.v2) {
    return {
      url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/run/ai-app/" + workflow.id,
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey },
      body: { nodeInfoList: nodes, instanceType: workflow.instanceType || "default" },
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
    const data = body && body.data;
    const fileName = data && (data.fileName || data.filename);
    if (!body || (body.code !== 0 && body.code !== 200) || typeof fileName !== "string" || !/^(api|openapi)\/[A-Za-z0-9_-]+\.[A-Za-z0-9]+$/.test(fileName) || data.type !== ctx.requestBody.mediaType)
      throw new Error("RunningHub upload did not return a valid asset");
    return {
      taskId: ctx.publicTaskId,
      taskData: {
        fileName: fileName, type: data.type, size: ctx.requestBody.size,
        previewURL: isMediaURL(data.download_url) ? data.download_url : "",
        expiresAt: Date.now() + ASSET_TTL_SECONDS * 1000, credential: assetCredential(ctx),
      },
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  const request = driverVideoRequest(ctx);
  const workflow = WORKFLOWS[request.model];
  if (
    !body ||
    ((workflow.graph || (!workflow.apiV2 && !workflow.v2)) && body.code !== 0) ||
    (!workflow.graph && (workflow.apiV2 || workflow.v2) && (body.errorCode || body.status === "FAILED" || (body.code !== undefined && body.code !== 0)))
  )
    throw new Error(submitFailureMessage(body));
  const id = !workflow.graph && (workflow.apiV2 || workflow.v2) ? body.taskId : body.data && body.data.taskId;
  if (typeof id !== "string" || !/^\d+$/.test(id)) throw new Error("Video submission did not return a valid taskId");
  return {
    taskId: id,
    taskData: !workflow.graph && (workflow.apiV2 || workflow.v2) ? body : { status: body.data.taskStatus || "QUEUED" },
    state: { seconds: request.seconds },
  };
}

export function buildQueryRequest(ctx) {
  if (typeof ctx.taskId !== "string" || !/^\d+$/.test(ctx.taskId)) throw new Error("Invalid video taskId");
  return {
    url: ctx.baseUrl.replace(/\/+$/, "") + "/openapi/v2/query",
    method: "POST",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + ctx.apiKey },
    body: { taskId: ctx.taskId },
  };
}

// RunningHub cancels queued and running tasks from one taskId space; the v1
// envelope carries the key in the body. A task that already ended is reported
// by code 817 and an unknown task by 807 — both surface as user-readable
// failures because the gateway refuses to settle an unknown upstream state.
export function buildCancelRequest(ctx) {
  if (typeof ctx.taskId !== "string" || !/^\d+$/.test(ctx.taskId)) throw new Error("Invalid video taskId");
  return {
    url: ctx.baseUrl.replace(/\/+$/, "") + "/task/openapi/cancel",
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: { apiKey: ctx.apiKey, taskId: ctx.taskId },
  };
}

export function parseCancelResponse(ctx, body) {
  if (!body || typeof body !== "object") throw new Error("Video task cancellation returned an unrecognized response");
  const code = body.code === undefined ? body.errorCode : body.code;
  if (code === 807) throw new Error("upstream task not found for this credential");
  if (code === 817) throw new Error("upstream task already finished");
  if (code !== 0) {
    const message = body.errorMessage || body.msg || body.message;
    throw new Error("Video task cancellation failed" + (message ? ": " + message : " (code " + String(code) + ")"));
  }
  return { action: "cancel", status: "cancelled" };
}

export function parseTaskResult(_ctx, body) {
  if (!body || typeof body !== "object") return { status: "UNKNOWN" };
  // A cancelled task leaves the query space entirely: RunningHub answers with
  // an empty status and errorCode 1004. Treat it as a user cancellation so
  // out-of-band cancels (vendor console) settle instead of poll-failing.
  if (!body.status && body.errorCode === "1004") return { status: "FAILURE", reason: "cancelled by user" };
  if (body.status === "SUCCESS") return videoURL(body) ? { status: "SUCCESS", progress: "100%", url: videoURL(body) } : { status: "UNKNOWN" };
  if (body.status === "FAILED") return { status: "FAILURE", reason: "Video generation failed (code " + String(body.errorCode || "unknown") + ")" };
  if (body.status === "CANCEL" || body.status === "CANCELLED") return { status: "FAILURE", reason: "cancelled by user" };
  if (body.status === "QUEUED") return { status: "QUEUED" };
  if (body.status === "RUNNING") return { status: "IN_PROGRESS" };
  return { status: "UNKNOWN" };
}

export function extractUsage(ctx) {
  return { seconds: ctx.action === "material_upload" ? 0 : driverVideoRequest(ctx).seconds };
}

export function extractUsageOnComplete(task, result) {
  if (task && task.action === "material_upload") return { seconds: 0 };
  if (!task || !task.state || !result || result.status !== "SUCCESS") return null;
  // taskCostTime is GPU execution time, not output video duration. Retain the
  // submitted duration even when RunningHub reports costs or render timings.
  return { seconds: numberField(task.state.seconds, undefined, "seconds", 4, 15) };
}

export const native = {
  upload: function (ctx) {
    if (ctx.body.kind !== "multipart") throw new Error("Upload requires multipart/form-data");
    const { fields, files } = ctx.body;
    const model = fields.model ? fields.model[0] : "h3";
    if (!Object.hasOwn(WORKFLOWS, model) || (fields.model && fields.model.length !== 1) || Object.keys(fields).some(key => key !== "model"))
      throw new Error("Upload accepts only one supported model field");
    if (files.length !== 1 || files[0].field !== "file" || files[0].size <= 0)
      throw new Error("Upload exactly one non-empty file in the file field");
    const file = files[0];
    const mediaType = file.mimeType.split("/")[0];
    if (!Object.hasOwn(ASSET_LIMITS, mediaType) || file.size > ASSET_LIMITS[mediaType] * 1024 * 1024)
      throw new Error("Upload a supported image, audio or video within its size limit");
    return { kind: "submit", model: model, action: "material_upload", requestBody: {
      fileRef: file.ref, filename: file.filename, mediaType: mediaType, size: file.size,
    } };
  },
  uploaded: function (_ctx, task) {
    return { id: task.task_id, type: task.data.type, size: task.data.size, expires_in: ASSET_TTL_SECONDS,
      preview_url: task.data.previewURL };
  },
};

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
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const { reference_image_previews: previews, ...body } = ctx.body.value;
      const request = videoRequest(body, ctx.upstreamModel || ctx.model);
      // These variants need their client-facing model for prompt optimization.
      if (["h3", "h3-opt", "h3-nsfw", "h3-nsfw-opt", "h3-pika", "h3-pika-opt"].includes(ctx.model)) request.model = ctx.model;
      if (ctx.model === "h3-pika-opt") {
        request.model = "h3-opt";
        request.runninghub_original_prompt = request.prompt;
      }
      const references = request.reference_images.concat(request.reference_audio, request.reference_videos || [request.reference_video]);
      const assetIDs = references.filter(isAssetID);
      if (request.reference_images.some(isAssetID)) {
        if (previews !== undefined && (!Array.isArray(previews) || previews.length !== request.reference_images.length || !previews.every(isMediaURL)))
          throw new Error("Reference image previews must contain one public URL per reference image");
        request.runninghub_image_assets = request.reference_images;
        request.reference_images = previews || [];
      } else if (previews !== undefined) {
        throw new Error("Reference image previews require an uploaded image ID");
      }
      const intent = {
        kind: "submit",
        model: ctx.model,
        action: "video_generation",
        requestBody: request,
      };
      if (assetIDs.length) intent.originTaskIds = assetIDs;
      return intent;
    },
    render: function (_ctx, task) {
      const output = { object: "video" };
      if (task.status === "SUCCESS") output.video_url = "/v1/videos/" + task.task_id + "/content";
      if (task.status === "FAILURE") output.error = { code: "video_generation_failed", message: "Video generation failed" };
      return output;
    },
  },
};
