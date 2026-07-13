package web

import "embed"

// FS contains the dashboard static assets (HTML/CSS/JS).
//
//go:embed index.html style.css app.js
var FS embed.FS
