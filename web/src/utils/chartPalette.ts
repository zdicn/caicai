/**
 * ECharts 图表色板 —— 全局唯一色值来源
 * 与 tokens.css 语义色保持一致；组件内不得再出现内联十六进制色值。
 */
/** 悬浮卡表面与文字（与 tokens.css 语义色对应，ECharts 需实色） */
export const SURFACE = {
  light: { bg: '#ffffff', border: 'rgba(26,30,36,0.16)', text: '#1a1e24' },
  dark: { bg: '#20242c', border: 'rgba(234,237,242,0.18)', text: '#eaedf2' },
} as const

export const PALETTE = {
  amber: '#d97b06', // 主色（琥珀）
  amberLight: '#f0a93a', // 辅助琥珀
  red: '#d64545', // 热 / 风险
  redLight: '#e05252',
  blue: '#3d7eea', // 冷 / 信息
  blueLight: '#5b9bf5',
  green: '#2e9e5b', // 正向 / 通过
  neutral: '#8b93a1', // 中性 / 冷号柱
} as const

/** 冷热分档柱色（热=红 / 温=琥珀 / 冷=中性灰） */
export function heatColor(level: string): string {
  return level === 'hot' ? PALETTE.red : level === 'cold' ? PALETTE.neutral : PALETTE.amber
}

/** 多系列折线默认色序列（走势/滚动率等） */
export const SERIES_COLORS = [
  PALETTE.amber,
  PALETTE.blue,
  PALETTE.green,
  PALETTE.red,
  PALETTE.amberLight,
  PALETTE.neutral,
] as const