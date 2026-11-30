export function coreVersion(raw?: string): string {
  const match = raw?.match(/(\d+\.\d+\.\d+)/);
  return match ? match[1] : '';
}
