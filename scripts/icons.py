"""Makes the app icons from build/appicon.svg. Needs: pip install cairosvg pillow"""
import io, pathlib
import cairosvg
from PIL import Image

build = pathlib.Path(__file__).resolve().parent.parent / "build"
png = cairosvg.svg2png(url=str(build / "appicon.svg"), output_width=1024, output_height=1024)
img = Image.open(io.BytesIO(png)).convert("RGBA")
img.save(build / "appicon.png")
img.save(build / "appicon.icns")
# Windows and Linux icons have no margin.
img.crop((90, 90, 934, 934)).resize((256, 256), Image.LANCZOS).save(
    build / "appicon.ico", sizes=[(s, s) for s in (16, 24, 32, 48, 64, 128, 256)])
