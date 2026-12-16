# /// script
# dependencies = ["cairosvg==2.9.1", "pillow==12.3.0"]
# ///
"""Regenerate the checked-in desktop icons with `uv run assets/icons.py`."""
from io import BytesIO
from pathlib import Path
from xml.etree import ElementTree as ET

import cairosvg
from PIL import Image, ImageFilter

assets = Path(__file__).parent
svg = ET.parse(assets / 'logo.svg').getroot()


def render(size):
    png = cairosvg.svg2png(bytestring=ET.tostring(svg), output_width=size, output_height=size)
    return Image.open(BytesIO(png)).convert('RGBA')


logo = render(1024)
logo.resize((64, 64), Image.Resampling.LANCZOS).save(assets / 'tray.png')
logo.save(assets / 'app.ico', sizes=[(n, n) for n in (16, 24, 32, 48, 64, 128, 256)])

# macOS icons use a padded 1024px canvas and a subtle shadow.
tile = render(848)
mac = Image.new('RGBA', (1024, 1024))
mac.paste((0, 0, 0, 72), (88, 104, 936, 952), tile.getchannel('A'))
mac = mac.filter(ImageFilter.GaussianBlur(16))
mac.alpha_composite(tile, (88, 88))
mac.save(assets / 'app.icns')

# macOS applies the menu bar foreground color to the alpha mask.
mark = svg.find(".//*[@id='mark']")
svg[:] = [mark]
svg.set('viewBox', '87 90 346 346')
for path in mark:
    path.set('fill', 'black')
render(144).resize((36, 36), Image.Resampling.LANCZOS).save(assets / 'tray-template.png')
