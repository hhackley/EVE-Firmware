"""Rebuild the EVE ASCII atlas using system Cairo and DejaVu Sans."""
import ctypes as c
import pathlib

lib = c.CDLL("libcairo.so.2")
p = c.c_void_p
i = c.c_int
d = c.c_double

def api(name, result, *args):
    f = getattr(lib, "cairo_" + name)
    f.restype, f.argtypes = result, args
    return f

surface = api("image_surface_create", p, i, i, i)(2, 1280, 960)
ctx = api("create", p, p)(surface)
api("set_source_rgba", None, p, d, d, d, d)(ctx, 1, 1, 1, 1)
widths = []
for weight in range(2):
    api("select_font_face", None, p, c.c_char_p, i, i)(ctx, b"DejaVu Sans", 0, weight)
    api("set_font_size", None, p, d)(ctx, 64)
    for n in range(96):
        glyph = bytes([n + 32])
        ext = (d * 6)()
        api("text_extents", None, p, c.c_char_p, p)(ctx, glyph, ext)
        widths.append(round(ext[4]))
        api("move_to", None, p, d, d)(ctx, n % 16 * 80 + 5, (n // 16 + 6 * weight) * 80 + 60)
        api("show_text", None, p, c.c_char_p)(ctx, glyph)
assert api("surface_write_to_png", i, p, c.c_char_p)(surface, b"atlas.png") == 0
pathlib.Path("widths.bin").write_bytes(bytes(widths))
