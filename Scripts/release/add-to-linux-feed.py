#!/usr/bin/env python3
"""Adds a release to one of the Linux feeds, newest first, as Sparkle's generate_appcast adds one to
the Mac's, making the feed when it's the first. The notes go in as Markdown, as Sparkle has them.

Usage: add-to-linux-feed.py <feed> <title> <version> <downloads URL> <notes.md> <arch>=<file>=<signature>...
"""

import os
import re
import sys
from email.utils import formatdate
from xml.sax.saxutils import escape, quoteattr

feed_path, title, version, downloads, notes_path, *files = sys.argv[1:]

if os.path.exists(feed_path):
    with open(feed_path, encoding="utf-8") as file:
        feed = file.read()
else:
    feed = f"""<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle" version="2.0">
    <channel>
        <title>{escape(title)}</title>
    </channel>
</rss>
"""

# A rehearsal can build the same version again.
for item in re.findall(r" *<item>.*?</item>\n", feed, flags=re.DOTALL):
    if f"<sparkle:version>{version}</sparkle:version>" in item:
        feed = feed.replace(item, "")

with open(notes_path, encoding="utf-8") as file:
    notes = file.read().replace("]]>", "]]]]><![CDATA[>")

enclosures = ""
for entry in files:
    arch, path, signature = entry.split("=", 2)
    url = f"{downloads}/{os.path.basename(path)}"
    enclosures += (
        f'            <enclosure sparkle:os="linux-{arch}" url={quoteattr(url)} length="{os.path.getsize(path)}"'
        f' type="application/octet-stream" sparkle:edSignature={quoteattr(signature)}/>\n'
    )

item = f"""        <item>
            <title>{version}</title>
            <pubDate>{formatdate(localtime=True)}</pubDate>
            <link>https://github.com/tjdraper/trestle/releases/tag/v{version}</link>
            <sparkle:version>{version}</sparkle:version>
            <sparkle:shortVersionString>{version}</sparkle:shortVersionString>
            <description sparkle:format="markdown"><![CDATA[{notes}]]></description>
{enclosures}        </item>
"""

heading = f"<title>{escape(title)}</title>\n"
if feed.count(heading) != 1:
    sys.exit(f"error: {feed_path} isn't the feed called {title}")
with open(feed_path, "w", encoding="utf-8") as file:
    file.write(feed.replace(heading, heading + item))
