#pragma once
#include <cstdint>

namespace tango::ime {

// Text colour of the input-mode icon, matching the taskbar: dark text on
// a light taskbar, white text on a dark one.
inline uint32_t mode_text_rgb(bool light_taskbar) { return light_taskbar ? 0x1F1F1Fu : 0xFFFFFFu; }

// tint_pixel turns a pixel of text drawn in white on transparent black into
// a straight-alpha ARGB pixel of colour rgb: the coverage (the brightest
// channel, so ClearType fringes count) becomes the alpha.
inline uint32_t tint_pixel(uint32_t drawn_white, uint32_t rgb) {
    const uint32_t r = (drawn_white >> 16) & 255, g = (drawn_white >> 8) & 255, b = drawn_white & 255;
    uint32_t alpha = r > g ? r : g;
    alpha = alpha > b ? alpha : b;
    if (!alpha) return 0;
    return (alpha << 24) | (rgb & 0xFFFFFFu);
}

} // namespace tango::ime
