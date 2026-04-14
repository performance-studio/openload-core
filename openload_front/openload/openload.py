import reflex as rx

from . import pages
from .pages.compare import compare

app = rx.App()

# Register compare page route
app.add_page(compare, route="/compare")
