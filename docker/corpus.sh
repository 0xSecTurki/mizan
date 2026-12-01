#!/bin/sh
set -eu
mkdir -p /corpus/raw
cd /corpus/raw
for f in \
	arwiki/latest/arwiki-latest-pages-articles1.xml-p1p340838.bz2 \
	arwikinews/latest/arwikinews-latest-pages-articles.xml.bz2 \
	arwikibooks/latest/arwikibooks-latest-pages-articles.xml.bz2 \
	arzwiki/latest/arzwiki-latest-pages-articles.xml.bz2; do
	wget -c "https://dumps.wikimedia.org/$f"
done
ls -l
