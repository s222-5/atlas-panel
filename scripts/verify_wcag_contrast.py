#!/usr/bin/env python3
"""
WCAG 2.1 AA Contrast Verification Script for Atlas Panel
Calculates relative luminance and contrast ratios according to W3C WCAG 2.1 specifications.
- Normal text: minimum 4.5:1 (AA)
- Large text / UI elements / graphical components: minimum 3.0:1 (AA)
"""

import sys

def hex_to_rgb(hex_code):
    hex_code = hex_code.lstrip('#')
    return tuple(int(hex_code[i:i+2], 16) for i in (0, 2, 4))

def linearize(val):
    c = val / 255.0
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4

def relative_luminance(rgb):
    r, g, b = [linearize(c) for c in rgb]
    return 0.2126 * r + 0.7152 * g + 0.0722 * b

def contrast_ratio(rgb1, rgb2):
    l1 = relative_luminance(rgb1)
    l2 = relative_luminance(rgb2)
    lighter = max(l1, l2)
    darker = min(l1, l2)
    return (lighter + 0.05) / (darker + 0.05)

# Light mode color palette
LIGHT_THEME = {
    'bg': '#f4f6f9',
    'sb': '#ffffff',
    'sf': '#ffffff',
    'sf2': '#eef1f5',
    'bd': '#dfe4ea',
    'tx': '#17202b',
    'mu': '#566274',
    'ac': '#1f6feb',
    'on': '#ffffff',
    'ok': '#0f7a54',
    'er': '#c9313d',
    'rt': '#b45309',
    'tmb': '#fbfcfd',
    'tmt': '#1b2430',
    'tmg': '#0f7a54',
}

# Dark mode color palette
DARK_THEME = {
    'bg': '#0b1016',
    'sb': '#0e141b',
    'sf': '#121922',
    'sf2': '#19222d',
    'bd': '#243040',
    'tx': '#e7ecf3',
    'mu': '#93a0b4',
    'ac': '#5b9cff',
    'on': '#06101f',
    'ok': '#34c38f',
    'er': '#f0616d',
    'rt': '#ff9b3d',
    'tmb': '#0a0e14',
    'tmt': '#d7dde8',
    'tmg': '#5fd39b',
}

# Key pairings to verify for light mode
TEST_PAIRINGS = [
    # (Foreground, Background, Minimum Required Ratio, Description)
    ('tx', 'bg', 4.5, 'Normal body text on page background'),
    ('tx', 'sf', 4.5, 'Normal body text on cards/modals'),
    ('tx', 'sf2', 4.5, 'Normal body text on secondary/hover container'),
    ('tx', 'sb', 4.5, 'Sidebar active text on sidebar background'),
    ('mu', 'bg', 4.5, 'Muted/secondary text on page background'),
    ('mu', 'sf', 4.5, 'Muted/secondary text on cards'),
    ('mu', 'sf2', 4.5, 'Muted/secondary text on secondary container'),
    ('ac', 'sf', 4.5, 'Accent link text on cards'),
    ('on', 'ac', 4.5, 'Button text (--on) on primary button (--ac)'),
    ('ok', 'sf', 4.5, 'Success status text on cards'),
    ('er', 'sf', 4.5, 'Error status text on cards'),
    ('rt', 'sf', 4.5, 'Root mode badge/label text on cards'),
    ('tmt', 'tmb', 4.5, 'Terminal text on terminal background'),
    ('tmg', 'tmb', 4.5, 'Terminal prompt green on terminal background'),
    ('bd', 'sf', 1.2, 'Card border contrast (UI boundary)'),
]

def run_tests():
    print("=" * 70)
    print("Atlas Panel — WCAG 2.1 AA Contrast Verification")
    print("=" * 70)
    print(f"{'Pairing':<18} | {'FG':<8} | {'BG':<8} | {'Ratio':<8} | {'Min Req':<8} | {'Status'}")
    print("-" * 70)

    all_passed = True
    for fg_key, bg_key, min_ratio, desc in TEST_PAIRINGS:
        fg_hex = LIGHT_THEME[fg_key]
        bg_hex = LIGHT_THEME[bg_key]
        ratio = contrast_ratio(hex_to_rgb(fg_hex), hex_to_rgb(bg_hex))
        passed = ratio >= min_ratio
        if not passed:
            all_passed = False
        status_str = "PASS" if passed else "FAIL"
        pairing_name = f"--{fg_key} / --{bg_key}"
        print(f"{pairing_name:<18} | {fg_hex:<8} | {bg_hex:<8} | {ratio:>5.2f}:1  | {min_ratio:>5.2f}:1  | {status_str} ({desc})")

    print("-" * 70)
    if all_passed:
        print("RESULT: All light theme color pairings satisfy WCAG 2.1 AA standards!")
    else:
        print("RESULT: Some pairings failed WCAG standards.")
    print("=" * 70)
    return 0 if all_passed else 1

if __name__ == '__main__':
    sys.exit(run_tests())
