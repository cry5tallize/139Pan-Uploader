/**
 * 通用格式化与展示工具。
 */

/** 字节 → 人类可读。 */
export function formatBytes(bytes: number, digits = 1): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  const i = Math.min(
    Math.floor(Math.log(bytes) / Math.log(1024)),
    units.length - 1,
  );
  const v = bytes / Math.pow(1024, i);
  return `${v.toFixed(i === 0 ? 0 : digits)} ${units[i]}`;
}

/** 百分比（保留 1 位）。 */
export function formatPercent(
  numerator: number,
  denominator: number,
  digits = 1,
): number {
  if (!denominator) return 0;
  return Math.min(
    100,
    Math.round((numerator / denominator) * 100 * Math.pow(10, digits)) /
      Math.pow(10, digits),
  );
}

/** ISO → 本地日期时间。 */
export function formatDateTime(iso: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** ISO → 本地日期。 */
export function formatDate(iso: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** 相对时间（"3 分钟前"）。 */
export function formatRelative(iso: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const diff = Date.now() - d.getTime();
  const sec = Math.floor(diff / 1000);
  if (sec < 60) return '刚刚';
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min} 分钟前`;
  const hr = Math.floor(min / 60);
  if (hr < 24) return `${hr} 小时前`;
  const day = Math.floor(hr / 24);
  if (day < 30) return `${day} 天前`;
  return formatDate(iso);
}

/** 秒数 → 紧凑时长，用于 ETA。 */
export function formatDuration(seconds: number | null | undefined): string {
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) return '--';
  const value = Math.ceil(seconds);
  if (value < 60) return `${value} 秒`;
  const minutes = Math.floor(value / 60);
  if (minutes < 60) return `${minutes} 分 ${value % 60} 秒`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时 ${minutes % 60} 分`;
  return `${Math.floor(hours / 24)} 天 ${hours % 24} 小时`;
}

/** 取文件扩展名（小写，不含点）。 */
export function extOf(name: string): string {
  const i = name.lastIndexOf('.');
  if (i < 0 || i === 0) return '';
  return name.slice(i + 1).toLowerCase();
}

const IMAGE_EXTS = new Set([
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'bmp',
  'svg',
  'ico',
  'heic',
  'avif',
]);
const VIDEO_EXTS = new Set([
  'mp4',
  'mkv',
  'mov',
  'avi',
  'wmv',
  'flv',
  'webm',
  'm4v',
  'rmvb',
  'rm',
]);
const AUDIO_EXTS = new Set([
  'mp3',
  'flac',
  'ape',
  'wav',
  'aac',
  'ogg',
  'm4a',
  'wma',
]);
const DOC_EXTS = new Set([
  'pdf',
  'doc',
  'docx',
  'xls',
  'xlsx',
  'ppt',
  'pptx',
  'txt',
  'md',
  'csv',
]);
const ARCHIVE_EXTS = new Set([
  'zip',
  'rar',
  '7z',
  'tar',
  'gz',
  'bz2',
  'xz',
  'iso',
]);

/** 文件类别，用于图标与色彩。 */
export type FileCategory =
  'image' | 'video' | 'audio' | 'doc' | 'archive' | 'code' | 'other';

const CODE_EXTS = new Set([
  'js',
  'ts',
  'jsx',
  'tsx',
  'vue',
  'py',
  'go',
  'java',
  'c',
  'cpp',
  'h',
  'rs',
  'rb',
  'php',
  'kt',
  'swift',
  'sh',
  'bat',
  'ps1',
  'json',
  'yaml',
  'yml',
  'toml',
  'ini',
  'xml',
  'html',
  'css',
  'scss',
  'less',
]);

export function categorize(name: string): FileCategory {
  const ext = extOf(name);
  if (IMAGE_EXTS.has(ext)) return 'image';
  if (VIDEO_EXTS.has(ext)) return 'video';
  if (AUDIO_EXTS.has(ext)) return 'audio';
  if (DOC_EXTS.has(ext)) return 'doc';
  if (ARCHIVE_EXTS.has(ext)) return 'archive';
  if (CODE_EXTS.has(ext)) return 'code';
  return 'other';
}

/** 路径拼接到相对路径，自动用 '/' 分隔；根目录 path 为 ''。 */
export function joinPath(base: string, segment: string): string {
  if (!base) return segment;
  if (!segment) return base;
  return `${base.replace(/\/$/, '')}/${segment}`;
}

/** 把相对路径拆成面包屑段（根目录返回空数组）。 */
export function splitPath(path: string): string[] {
  if (!path) return [];
  return path.split('/').filter(Boolean);
}
