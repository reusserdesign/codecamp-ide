/** @type {import('tailwindcss').Config} */
// The whole UI is built on the `neutral` ramp (high steps = backgrounds, low
// steps = text). Driving it from CSS variables lets a single `.light` class on
// <html> invert the ramp at runtime — so every existing bg-/text-/border-neutral
// utility flips to light mode without touching call sites. Values live in
// index.css (:root = dark default, html.light = inverted).
const n = (v) => `rgb(var(--n${v}) / <alpha-value>)`

export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        neutral: {
          50: n(50),
          100: n(100),
          200: n(200),
          300: n(300),
          400: n(400),
          500: n(500),
          600: n(600),
          700: n(700),
          800: n(800),
          900: n(900),
          950: n(950),
        },
      },
    },
  },
  plugins: [],
}
