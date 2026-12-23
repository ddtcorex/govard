// Test-only colour math shared by the contrast tests. Computed colours come
// back as oklch(...) from the stylesheet, so the behaviour test converts each
// one to RGBA bytes through a 1x1 canvas in the page and hands those strings
// to these helpers.

const clamp = (value, min, max) => Math.min(max, Math.max(min, value));

/**
 * Parse #rgb, #rrggbb, rgb(...) and rgba(...) into { r, g, b, a } where the
 * channels are 0-255 and alpha is 0-1.
 */
export const parseColor = (value) => {
  if (
    value &&
    typeof value === "object" &&
    "r" in value &&
    "g" in value &&
    "b" in value
  ) {
    return {
      r: Number(value.r),
      g: Number(value.g),
      b: Number(value.b),
      a: value.a === undefined ? 1 : clamp(Number(value.a), 0, 1),
    };
  }
  const text = String(value ?? "").trim().toLowerCase();
  const hex = text.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/);
  if (hex) {
    const raw =
      hex[1].length === 3
        ? hex[1]
            .split("")
            .map((char) => char + char)
            .join("")
        : hex[1];
    return {
      r: parseInt(raw.slice(0, 2), 16),
      g: parseInt(raw.slice(2, 4), 16),
      b: parseInt(raw.slice(4, 6), 16),
      a: 1,
    };
  }
  const rgb = text.match(
    /^rgba?\(\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)\s*[,\s]\s*([0-9.]+)(?:\s*[,/]\s*([0-9.]+)(%?))?\s*\)$/,
  );
  if (rgb) {
    let alpha = 1;
    if (rgb[4] !== undefined) {
      alpha = rgb[5] ? Number(rgb[4]) / 100 : Number(rgb[4]);
    }
    return {
      r: Number(rgb[1]),
      g: Number(rgb[2]),
      b: Number(rgb[3]),
      a: clamp(alpha, 0, 1),
    };
  }
  throw new Error(`unsupported color: ${value}`);
};

export const relativeLuminance = (color) => {
  const { r, g, b } = parseColor(color);
  const channel = (value) => {
    const normalized = clamp(value, 0, 255) / 255;
    return normalized <= 0.03928
      ? normalized / 12.92
      : ((normalized + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
};

/** Source-over compositing of foreground over an opaque background. */
export const composite = (foreground, background) => {
  const fg = parseColor(foreground);
  const bg = parseColor(background);
  const alpha = fg.a + bg.a * (1 - fg.a);
  if (alpha === 0) {
    return { r: 0, g: 0, b: 0, a: 0 };
  }
  const channel = (front, back) =>
    (front * fg.a + back * bg.a * (1 - fg.a)) / alpha;
  return {
    r: channel(fg.r, bg.r),
    g: channel(fg.g, bg.g),
    b: channel(fg.b, bg.b),
    a: alpha,
  };
};

export const contrastRatio = (colorA, colorB) => {
  const a = relativeLuminance(colorA);
  const b = relativeLuminance(colorB);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
};
