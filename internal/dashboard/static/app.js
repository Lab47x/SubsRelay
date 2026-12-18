"use strict";
(() => {
const demo = false;
const glyphs = {
  "Activity": "<path d=\"M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2\"/>",
  "AppWindow": "<rect x=\"2\" y=\"4\" width=\"20\" height=\"16\" rx=\"2\"/><path d=\"M10 4v4\"/><path d=\"M2 8h20\"/><path d=\"M6 4v4\"/>",
  "ArrowDown": "<path d=\"M12 5v14\"/><path d=\"m19 12-7 7-7-7\"/>",
  "ArrowLeft": "<path d=\"m12 19-7-7 7-7\"/><path d=\"M19 12H5\"/>",
  "ArrowLeftRight": "<path d=\"M8 3 4 7l4 4\"/><path d=\"M4 7h16\"/><path d=\"m16 21 4-4-4-4\"/><path d=\"M20 17H4\"/>",
  "ArrowRight": "<path d=\"M5 12h14\"/><path d=\"m12 5 7 7-7 7\"/>",
  "ArrowUp": "<path d=\"m5 12 7-7 7 7\"/><path d=\"M12 19V5\"/>",
  "ArrowUpDown": "<path d=\"m21 16-4 4-4-4\"/><path d=\"M17 20V4\"/><path d=\"m3 8 4-4 4 4\"/><path d=\"M7 4v16\"/>",
  "ArrowUpRight": "<path d=\"M7 7h10v10\"/><path d=\"M7 17 17 7\"/>",
  "AudioLines": "<path d=\"M2 10v3\"/><path d=\"M6 6v11\"/><path d=\"M10 3v18\"/><path d=\"M14 8v7\"/><path d=\"M18 5v13\"/><path d=\"M22 10v3\"/>",
  "Blocks": "<path d=\"M10 22V7a1 1 0 0 0-1-1H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5a1 1 0 0 0-1-1H2\"/><rect x=\"14\" y=\"2\" width=\"8\" height=\"8\" rx=\"1\"/>",
  "BookOpen": "<path d=\"M12 7v14\"/><path d=\"M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z\"/>",
  "Bot": "<path d=\"M12 8V4H8\"/><rect width=\"16\" height=\"12\" x=\"4\" y=\"8\" rx=\"2\"/><path d=\"M2 14h2\"/><path d=\"M20 14h2\"/><path d=\"M15 13v2\"/><path d=\"M9 13v2\"/>",
  "Box": "<path d=\"M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z\"/><path d=\"m3.3 7 8.7 5 8.7-5\"/><path d=\"M12 22V12\"/>",
  "ChartColumnBig": "<path d=\"M3 3v16a2 2 0 0 0 2 2h16\"/><rect x=\"15\" y=\"5\" width=\"4\" height=\"12\" rx=\"1\"/><rect x=\"7\" y=\"8\" width=\"4\" height=\"9\" rx=\"1\"/>",
  "ChartNoAxesCombined": "<path d=\"M12 16v5\"/><path d=\"M16 14v7\"/><path d=\"M20 10v11\"/><path d=\"m22 3-8.646 8.646a.5.5 0 0 1-.708 0L9.354 8.354a.5.5 0 0 0-.707 0L2 15\"/><path d=\"M4 18v3\"/><path d=\"M8 14v7\"/>",
  "ChartSpline": "<path d=\"M3 3v16a2 2 0 0 0 2 2h16\"/><path d=\"M7 16c.5-2 1.5-7 4-7 2 0 2 3 4 3 2.5 0 4.5-5 5-7\"/>",
  "Check": "<path d=\"M20 6 9 17l-5-5\"/>",
  "ChevronLeft": "<path d=\"m15 18-6-6 6-6\"/>",
  "ChevronRight": "<path d=\"m9 18 6-6-6-6\"/>",
  "ChevronsUpDown": "<path d=\"m7 15 5 5 5-5\"/><path d=\"m7 9 5-5 5 5\"/>",
  "Circle": "<circle cx=\"12\" cy=\"12\" r=\"10\"/>",
  "CircleAlert": "<circle cx=\"12\" cy=\"12\" r=\"10\"/><line x1=\"12\" x2=\"12\" y1=\"8\" y2=\"12\"/><line x1=\"12\" x2=\"12.01\" y1=\"16\" y2=\"16\"/>",
  "CircleCheck": "<circle cx=\"12\" cy=\"12\" r=\"10\"/><path d=\"m9 12 2 2 4-4\"/>",
  "CircleDollarSign": "<circle cx=\"12\" cy=\"12\" r=\"10\"/><path d=\"M16 8h-6a2 2 0 1 0 0 4h4a2 2 0 1 1 0 4H8\"/><path d=\"M12 18V6\"/>",
  "Clipboard": "<rect width=\"8\" height=\"4\" x=\"8\" y=\"2\" rx=\"1\" ry=\"1\"/><path d=\"M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2\"/>",
  "Cloud": "<path d=\"M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z\"/>",
  "Code": "<path d=\"m16 18 6-6-6-6\"/><path d=\"m8 6-6 6 6 6\"/>",
  "CodeXml": "<path d=\"m18 16 4-4-4-4\"/><path d=\"m6 8-4 4 4 4\"/><path d=\"m14.5 4-5 16\"/>",
  "Copy": "<rect width=\"14\" height=\"14\" x=\"8\" y=\"8\" rx=\"2\" ry=\"2\"/><path d=\"M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2\"/>",
  "Delete": "<path d=\"M10 5a2 2 0 0 0-1.344.519l-6.328 5.74a1 1 0 0 0 0 1.481l6.328 5.741A2 2 0 0 0 10 19h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2z\"/><path d=\"m12 9 6 6\"/><path d=\"m18 9-6 6\"/>",
  "FileDown": "<path d=\"M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z\"/><path d=\"M14 2v5a1 1 0 0 0 1 1h5\"/><path d=\"M12 18v-6\"/><path d=\"m9 15 3 3 3-3\"/>",
  "Filter": "<path d=\"M10 20a1 1 0 0 0 .553.895l2 1A1 1 0 0 0 14 21v-7a2 2 0 0 1 .517-1.341L21.74 4.67A1 1 0 0 0 21 3H3a1 1 0 0 0-.742 1.67l7.225 7.989A2 2 0 0 1 10 14z\"/>",
  "FolderOpen": "<path d=\"m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2\"/>",
  "Globe": "<circle cx=\"12\" cy=\"12\" r=\"10\"/><path d=\"M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20\"/><path d=\"M2 12h20\"/>",
  "Group": "<path d=\"M3 7V5c0-1.1.9-2 2-2h2\"/><path d=\"M17 3h2c1.1 0 2 .9 2 2v2\"/><path d=\"M21 17v2c0 1.1-.9 2-2 2h-2\"/><path d=\"M7 21H5c-1.1 0-2-.9-2-2v-2\"/><rect width=\"7\" height=\"5\" x=\"7\" y=\"7\" rx=\"1\"/><rect width=\"7\" height=\"5\" x=\"10\" y=\"12\" rx=\"1\"/>",
  "Home": "<path d=\"M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8\"/><path d=\"M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z\"/>",
  "Infinity": "<path d=\"M6 16c5 0 7-8 12-8a4 4 0 0 1 0 8c-5 0-7-8-12-8a4 4 0 1 0 0 8\"/>",
  "Info": "<circle cx=\"12\" cy=\"12\" r=\"10\"/><path d=\"M12 16v-4\"/><path d=\"M12 8h.01\"/>",
  "Inspect": "<path d=\"M12.034 12.681a.498.498 0 0 1 .647-.647l9 3.5a.5.5 0 0 1-.033.943l-3.444 1.068a1 1 0 0 0-.66.66l-1.067 3.443a.5.5 0 0 1-.943.033z\"/><path d=\"M21 11V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h6\"/>",
  "Key": "<path d=\"m15.5 7.5 2.3 2.3a1 1 0 0 0 1.4 0l2.1-2.1a1 1 0 0 0 0-1.4L19 4\"/><path d=\"m21 2-9.6 9.6\"/><circle cx=\"7.5\" cy=\"15.5\" r=\"5.5\"/>",
  "KeyRound": "<path d=\"M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z\"/><circle cx=\"16.5\" cy=\"7.5\" r=\".5\" fill=\"currentColor\"/>",
  "Layers": "<path d=\"M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z\"/><path d=\"M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12\"/><path d=\"M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17\"/>",
  "LayoutDashboard": "<rect width=\"7\" height=\"9\" x=\"3\" y=\"3\" rx=\"1\"/><rect width=\"7\" height=\"5\" x=\"14\" y=\"3\" rx=\"1\"/><rect width=\"7\" height=\"9\" x=\"14\" y=\"12\" rx=\"1\"/><rect width=\"7\" height=\"5\" x=\"3\" y=\"16\" rx=\"1\"/>",
  "Link": "<path d=\"M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71\"/><path d=\"M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71\"/>",
  "ListFilter": "<path d=\"M2 5h20\"/><path d=\"M6 12h12\"/><path d=\"M9 19h6\"/>",
  "LockKeyhole": "<circle cx=\"12\" cy=\"16\" r=\"1\"/><rect x=\"3\" y=\"10\" width=\"18\" height=\"12\" rx=\"2\"/><path d=\"M7 10V7a5 5 0 0 1 10 0v3\"/>",
  "LogOut": "<path d=\"m16 17 5-5-5-5\"/><path d=\"M21 12H9\"/><path d=\"M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4\"/>",
  "Logs": "<path d=\"M3 5h1\"/><path d=\"M3 12h1\"/><path d=\"M3 19h1\"/><path d=\"M8 5h1\"/><path d=\"M8 12h1\"/><path d=\"M8 19h1\"/><path d=\"M13 5h8\"/><path d=\"M13 12h8\"/><path d=\"M13 19h8\"/>",
  "Map": "<path d=\"M14.106 5.553a2 2 0 0 0 1.788 0l3.659-1.83A1 1 0 0 1 21 4.619v12.764a1 1 0 0 1-.553.894l-4.553 2.277a2 2 0 0 1-1.788 0l-4.212-2.106a2 2 0 0 0-1.788 0l-3.659 1.83A1 1 0 0 1 3 19.381V6.618a1 1 0 0 1 .553-.894l4.553-2.277a2 2 0 0 1 1.788 0z\"/><path d=\"M15 5.764v15\"/><path d=\"M9 3.236v15\"/>",
  "Menu": "<path d=\"M4 5h16\"/><path d=\"M4 12h16\"/><path d=\"M4 19h16\"/>",
  "Monitor": "<rect width=\"20\" height=\"14\" x=\"2\" y=\"3\" rx=\"2\"/><line x1=\"8\" x2=\"16\" y1=\"21\" y2=\"21\"/><line x1=\"12\" x2=\"12\" y1=\"17\" y2=\"21\"/>",
  "Moon": "<path d=\"M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401\"/>",
  "Network": "<rect x=\"16\" y=\"16\" width=\"6\" height=\"6\" rx=\"1\"/><rect x=\"2\" y=\"16\" width=\"6\" height=\"6\" rx=\"1\"/><rect x=\"9\" y=\"2\" width=\"6\" height=\"6\" rx=\"1\"/><path d=\"M5 16v-3a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v3\"/><path d=\"M12 12V8\"/>",
  "PanelsTopLeft": "<rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\"/><path d=\"M3 9h18\"/><path d=\"M9 21V9\"/>",
  "Pause": "<rect x=\"14\" y=\"3\" width=\"5\" height=\"18\" rx=\"1\"/><rect x=\"5\" y=\"3\" width=\"5\" height=\"18\" rx=\"1\"/>",
  "Play": "<path d=\"M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z\"/>",
  "Plus": "<path d=\"M5 12h14\"/><path d=\"M12 5v14\"/>",
  "Quote": "<path d=\"M16 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z\"/><path d=\"M5 3a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2 1 1 0 0 1 1 1v1a2 2 0 0 1-2 2 1 1 0 0 0-1 1v2a1 1 0 0 0 1 1 6 6 0 0 0 6-6V5a2 2 0 0 0-2-2z\"/>",
  "Radio": "<path d=\"M16.247 7.761a6 6 0 0 1 0 8.478\"/><path d=\"M19.075 4.933a10 10 0 0 1 0 14.134\"/><path d=\"M4.925 19.067a10 10 0 0 1 0-14.134\"/><path d=\"M7.753 16.239a6 6 0 0 1 0-8.478\"/><circle cx=\"12\" cy=\"12\" r=\"2\"/>",
  "RefreshCw": "<path d=\"M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8\"/><path d=\"M21 3v5h-5\"/><path d=\"M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16\"/><path d=\"M8 16H3v5\"/>",
  "Replace": "<path d=\"M14 4a1 1 0 0 1 1-1\"/><path d=\"M15 10a1 1 0 0 1-1-1\"/><path d=\"M21 4a1 1 0 0 0-1-1\"/><path d=\"M21 9a1 1 0 0 1-1 1\"/><path d=\"m3 7 3 3 3-3\"/><path d=\"M6 10V5a2 2 0 0 1 2-2h2\"/><rect x=\"3\" y=\"14\" width=\"7\" height=\"7\" rx=\"1\"/>",
  "Rocket": "<path d=\"M12 15v5s3.03-.55 4-2c1.08-1.62 0-5 0-5\"/><path d=\"M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09\"/><path d=\"M9 12a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.4 22.4 0 0 1-4 2z\"/><path d=\"M9 12H4s.55-3.03 2-4c1.62-1.08 5 .05 5 .05\"/>",
  "Save": "<path d=\"M15.2 3a2 2 0 0 1 1.4.6l3.8 3.8a2 2 0 0 1 .6 1.4V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z\"/><path d=\"M17 21v-7a1 1 0 0 0-1-1H8a1 1 0 0 0-1 1v7\"/><path d=\"M7 3v4a1 1 0 0 0 1 1h7\"/>",
  "ScrollText": "<path d=\"M15 12h-5\"/><path d=\"M15 8h-5\"/><path d=\"M19 17V5a2 2 0 0 0-2-2H4\"/><path d=\"M8 21h12a2 2 0 0 0 2-2v-1a1 1 0 0 0-1-1H11a1 1 0 0 0-1 1v1a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v2a1 1 0 0 0 1 1h3\"/>",
  "Search": "<path d=\"m21 21-4.34-4.34\"/><circle cx=\"11\" cy=\"11\" r=\"8\"/>",
  "Send": "<path d=\"M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11z\"/><path d=\"m21.854 2.147-10.94 10.939\"/>",
  "Server": "<rect width=\"20\" height=\"8\" x=\"2\" y=\"2\" rx=\"2\" ry=\"2\"/><rect width=\"20\" height=\"8\" x=\"2\" y=\"14\" rx=\"2\" ry=\"2\"/><line x1=\"6\" x2=\"6.01\" y1=\"6\" y2=\"6\"/><line x1=\"6\" x2=\"6.01\" y1=\"18\" y2=\"18\"/>",
  "Settings": "<path d=\"M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915\"/><circle cx=\"12\" cy=\"12\" r=\"3\"/>",
  "Settings2": "<path d=\"M14 17H5\"/><path d=\"M19 7h-9\"/><circle cx=\"17\" cy=\"17\" r=\"3\"/><circle cx=\"7\" cy=\"7\" r=\"3\"/>",
  "Shell": "<path d=\"M14 11a2 2 0 1 1-4 0 4 4 0 0 1 8 0 6 6 0 0 1-12 0 8 8 0 0 1 16 0 10 10 0 1 1-20 0 11.93 11.93 0 0 1 2.42-7.22 2 2 0 1 1 3.16 2.44\"/>",
  "ShieldCheck": "<path d=\"M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z\"/><path d=\"m9 12 2 2 4-4\"/>",
  "SlidersHorizontal": "<path d=\"M10 5H3\"/><path d=\"M12 19H3\"/><path d=\"M14 3v4\"/><path d=\"M16 17v4\"/><path d=\"M21 12h-9\"/><path d=\"M21 19h-5\"/><path d=\"M21 5h-7\"/><path d=\"M8 10v4\"/><path d=\"M8 12H3\"/>",
  "SquareTerminal": "<path d=\"m7 11 2-2-2-2\"/><path d=\"M11 13h4\"/><rect width=\"18\" height=\"18\" x=\"3\" y=\"3\" rx=\"2\" ry=\"2\"/>",
  "Sun": "<circle cx=\"12\" cy=\"12\" r=\"4\"/><path d=\"M12 2v2\"/><path d=\"M12 20v2\"/><path d=\"m4.93 4.93 1.41 1.41\"/><path d=\"m17.66 17.66 1.41 1.41\"/><path d=\"M2 12h2\"/><path d=\"M20 12h2\"/><path d=\"m6.34 17.66-1.41 1.41\"/><path d=\"m19.07 4.93-1.41 1.41\"/>",
  "SunMoon": "<path d=\"M12 2v2\"/><path d=\"M14.837 16.385a6 6 0 1 1-7.223-7.222c.624-.147.97.66.715 1.248a4 4 0 0 0 5.26 5.259c.589-.255 1.396.09 1.248.715\"/><path d=\"M16 12a4 4 0 0 0-4-4\"/><path d=\"m19 5-1.256 1.256\"/><path d=\"M20 12h2\"/>",
  "Trash2": "<path d=\"M10 11v6\"/><path d=\"M14 11v6\"/><path d=\"M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6\"/><path d=\"M3 6h18\"/><path d=\"M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2\"/>",
  "Type": "<path d=\"M12 4v16\"/><path d=\"M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2\"/><path d=\"M9 20h6\"/>",
  "Unplug": "<path d=\"m19 5 3-3\"/><path d=\"m2 22 3-3\"/><path d=\"M6.3 20.3a2.4 2.4 0 0 0 3.4 0L12 18l-6-6-2.3 2.3a2.4 2.4 0 0 0 0 3.4Z\"/><path d=\"M7.5 13.5 10 11\"/><path d=\"M10.5 16.5 13 14\"/><path d=\"m12 6 6 6 2.3-2.3a2.4 2.4 0 0 0 0-3.4l-2.6-2.6a2.4 2.4 0 0 0-3.4 0Z\"/>",
  "UserRound": "<circle cx=\"12\" cy=\"8\" r=\"5\"/><path d=\"M20 21a8 8 0 0 0-16 0\"/>",
  "Variable": "<path d=\"M8 21s-4-3-4-9 4-9 4-9\"/><path d=\"M16 3s4 3 4 9-4 9-4 9\"/><line x1=\"15\" x2=\"9\" y1=\"9\" y2=\"15\"/><line x1=\"9\" x2=\"15\" y1=\"9\" y2=\"15\"/>",
  "View": "<path d=\"M21 17v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-2\"/><path d=\"M21 7V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v2\"/><circle cx=\"12\" cy=\"12\" r=\"1\"/><path d=\"M18.944 12.33a1 1 0 0 0 0-.66 7.5 7.5 0 0 0-13.888 0 1 1 0 0 0 0 .66 7.5 7.5 0 0 0 13.888 0\"/>",
  "Workflow": "<rect width=\"8\" height=\"8\" x=\"3\" y=\"3\" rx=\"2\"/><path d=\"M7 11v4a2 2 0 0 0 2 2h4\"/><rect width=\"8\" height=\"8\" x=\"13\" y=\"13\" rx=\"2\"/>",
  "X": "<path d=\"M18 6 6 18\"/><path d=\"m6 6 12 12\"/>"
};
// core.ts
// Shared view helpers. Only text escaped by esc() can appear inside markup.
                           
                                            
                  
                                              
 
const $ = (id        ) => document.getElementById(id) 
const esc = (s     ) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] ,
  )
const num = (n        ) => Number(n || 0).toLocaleString('en-US')
const compact = (n        ) =>
  Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 }).format(n || 0)
// agid's messages start in lower case, as Go errors do. Show them as sentences.
const sentence = (s     ) => {
  const text = String(s ?? '')
  return text.charAt(0).toUpperCase() + text.slice(1)
}
const usd = (n        ) => (n == null ? '–' : '$' + Number(n).toFixed(n > 0 && n < 1 ? 4 : 2))
const ms = (n        ) => (!n ? '–' : n < 1000 ? num(n) + ' ms' : (n / 1000).toFixed(2) + ' s')
const when = (n        ) =>
  n ? new Date(n * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' }) : '–'
function ago(n        ) {
  if (!n) return 'Never'
  const seconds = Math.max(0, Date.now() / 1000 - n)
  return seconds < 5
    ? 'Just now'
    : seconds < 60
      ? Math.floor(seconds) + 's ago'
      : seconds < 3600
        ? Math.floor(seconds / 60) + 'm ago'
        : seconds < 86400
          ? Math.floor(seconds / 3600) + 'h ago'
          : seconds < 7 * 86400
            ? Math.floor(seconds / 86400) + 'd ago'
            : new Date(n * 1000).toLocaleDateString('en-GB', { dateStyle: 'medium' })
}
const titles = {
  overview: 'Overview',
  usage: 'Usage',
  logs: 'Logs',
  keys: 'API keys',
  providers: 'Providers',
  settings: 'Settings',
  start: 'Get started',
}
const navIcons = {
  overview: 'LayoutDashboard',
  usage: 'ChartNoAxesCombined',
  logs: 'ScrollText',
  keys: 'KeyRound',
  providers: 'Blocks',
  settings: 'Settings2',
  start: 'Rocket',
}
const state = { page: '', days: 30 }
// Provider names as agid reports them. Local sources are named by the user; Ollama and LM Studio
// default to ollama and lmstudio. agid logs a request for a model it doesn't know as unknown.
const PROVIDERS = ['claude-code', 'codex', 'antigravity', 'openrouter', 'chatgpt', 'ollama', 'lmstudio']
const label = (name        )         =>
  (
    ({
      'claude-code': 'Claude Code',
      codex: 'Codex',
      antigravity: 'Antigravity',
      openrouter: 'OpenRouter',
      chatgpt: 'ChatGPT',
      ollama: 'Ollama',
      lmstudio: 'LM Studio',
      unknown: 'Other',
    })[name] ||
    name ||
    'Other'
  ).toString()
const color = (name        ) => (PROVIDERS.includes(name) ? 'var(' + '--p-' + name + ')' : 'var(--quiet)')
function icon(name        , size = 17) {
  const inner = Object.hasOwn(glyphs, name) ? glyphs[name] : glyphs.Circle
  return (
    '<svg aria-hidden="true" class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" width="' +
    size +
    '" height="' +
    size +
    '">' +
    inner +
    '</svg>'
  )
}
let brandCounter = 0
function brand(provider        , size = 22) {
  return (
    '<span aria-hidden="true" class="provider-icon" style="width:' +
    size +
    'px;height:' +
    size +
    'px;color:' +
    color(provider) +
    '">' +
    (Object.hasOwn(providerMarks, provider)
      ? providerMarks[provider]
          .replace('id="gem"', 'id="gem' + ++brandCounter + '"')
          .replace('url(#gem)', 'url(#gem' + brandCounter + ')')
      : icon('Box', size)) +
    '</span>'
  )
}
const pill = (text        , tone = 'neutral') =>
  '<span class="pill ' + esc(tone) + '"><i></i>' + esc(text) + '</span>'
function empty(iconName        , title        , description        ) {
  return (
    '<div class="empty-state">' +
    icon(iconName, 26) +
    '<h3>' +
    esc(title) +
    '</h3><p class="muted">' +
    esc(description) +
    '</p></div>'
  )
}
let toastTimer = 0
function toast(message        , isError = false) {
  const box = $('toasts')
  if (!box) return
  box.classList.toggle('bad', isError)
  box.innerHTML = icon(isError ? 'CircleAlert' : 'CircleCheck', 19) + '<span>' + esc(message) + '</span>'
  clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => box.replaceChildren(), isError ? 6500 : 3200)
}
async function copy(text        ) {
  try {
    await navigator.clipboard.writeText(text)
    toast('Copied to clipboard')
    return true
  } catch {
    toast('Clipboard unavailable. Select the text and copy it manually.', true)
    return false
  }
}
const sheet = $('sheet')                     
function closeModal() {
  if (sheet.open) sheet.close()
}
sheet.addEventListener('close', () => {
  if (sheet.open) return

  document.body.append($('toasts'))
  sheet.replaceChildren()
})
sheet.addEventListener('click', (e) => {
  if ((e.target           ).closest('[data-close]')) closeModal()
  if (e.target === sheet) {
    const box = sheet.getBoundingClientRect()
    if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom)
      closeModal()
  }
})
function modal(title        , innerHtml        , kind = 'normal') {
  const notices = $('toasts')
  sheet.className = kind
  sheet.innerHTML =
    '<div class="modal-head between"><h2 id="modal-title">' +
    esc(title) +
    '</h2><button type="button" class="btn ghost square sm" data-close aria-label="Close">' +
    icon('X', 19) +
    '</button></div>' +
    innerHtml
  sheet.append(notices)
  if (!sheet.open) sheet.showModal()
  sheet.scrollTop = 0
  return sheet
}
let session = 0
async function api(path        , opts              = {})               {
  const initial = session
  if (demo) return demoApi(path, opts)
  const res = await fetch('api/' + path, {
    ...opts,
    credentials: 'same-origin',
    mode: 'same-origin',
    cache: 'no-store',
    headers: { 'Content-Type': 'application/json', 'X-Agid-Dashboard': '1', ...opts.headers },
  })
  const body = await res.json().catch(() => null)
  if (initial !== session) throw new Error('login required')
  if (res.status === 401 && path !== 'login') {
    showLogin(body?.password_set)
    throw new Error('login required')
  }
  if (!res.ok || !body)
    throw Object.assign(
      new Error(sentence(body?.error) || (res.ok ? 'Unexpected response from agid' : res.statusText)),
      { status: res.status, body },
    )
  return body
}
const post = (path        , body      ) =>
  api(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
function mount(html        , actionsHtml = '')          {
  if (!state.page || !document.getElementById('content')) return false
  $('content').innerHTML = html
  $('actions').innerHTML = actionsHtml
  return true
}

;
// keys.ts
// Keep issued values in the one-time dialog only. The list API exposes a prefix.
                    
            
              
                
                           
                                                       
                 
                 
                    
                     
                      
                       
                     
 
                        
                  
                                                   
                
 
                                                                     
                                                                    

function keyGlyph(name        ) {
  const glyph = /n8n|flow|automation/i.test(name)
    ? icon('Workflow', 19)
    : /code|cursor|continue/i.test(name)
      ? icon('CodeXml', 19)
      : /bot|agent|hermes/i.test(name)
        ? icon('Bot', 19)
        : /script|terminal|cli\b/i.test(name)
          ? icon('SquareTerminal', 19)
          : /web|chat/i.test(name)
            ? icon('AppWindow', 19)
            : icon('KeyRound', 18)
  return `<span class="key-glyph">${glyph}</span>`
}

function keyBadge(key          ) {
  const tone = key.active
    ? 'ok'
    : key.status === 'expired'
      ? 'warn'
      : key.status === 'revoked'
        ? 'err'
        : 'neutral'
  return pill(key.status.charAt(0).toUpperCase() + key.status.slice(1), tone)
}

function keyScope(key          ) {
  return key.scope === 'global' ? `${icon('Globe', 15)} Global` : `${icon('Monitor', 15)} Local`
}

async function loadKeys() {
  const epoch = pageLoad
  const data               = await api('keys')
  if (state.page !== 'keys' || pageLoad !== epoch) return
  const keys = data.keys
  const active = keys.filter((k) => k.active).length
  const sections = [
    ['All keys', keys.length],
    ['Active', active],
    ['Inactive', keys.length - active],
  ]
  const actions = `<button id="key-create" class="btn primary">${icon('Plus')} Create key</button>`
  const header = `<div class="key-tools between wrap">
    <div class="tabs" role="group" aria-label="Filter by key status">${sections
      .map(
        ([name, n], i) =>
          `<button data-key-group="${i}">${name} <span class="key-count">${n}</span></button>`,
      )
      .join('')}</div>
    <label class="key-search">${icon('Search', 16)}<input id="key-query" type="search" placeholder="Search keys" aria-label="Search keys by name, prefix or profile" autocomplete="off"></label>
  </div>`
  const body = keys.length
    ? `${header}<div id="key-list"></div>
    <div class="key-note row muted">${icon('ShieldCheck', 17)}<span>Only key prefixes are visible here. Rotate a lost key to replace it.</span></div>`
    : empty(
        'KeyRound',
        'Create your first API key',
        'Use a separate key for each app to track its usage and manage access.',
      )
  if (!mount(`<section class="card key-panel" aria-label="Your keys">${body}</section>`, actions)) return
  $('key-create').onclick = () => keyForm(data)
  if (!keys.length) return

  const search = $('key-query')                    
  const tabs = document.querySelectorAll                   ('[data-key-group]')
  let selected = 0
  function draw() {
    const query = search.value.trim().toLowerCase()
    tabs.forEach((button, i) => {
      button.classList.toggle('active', i === selected)
      button.setAttribute('aria-pressed', String(i === selected))
    })
    const rows = keys.filter(
      (k) =>
        (!selected || k.active === (selected === 1)) &&
        [k.name, k.profile, k.prefix, k.status, k.scope].some((text) => text?.toLowerCase().includes(query)),
    )
    const list = $('key-list')
    list.innerHTML = rows.length
      ? `<div class="table-wrap"><table class="key-table">
      <thead><tr><th>App / key</th><th>Status</th><th>Profile</th><th>Scope</th><th>Last used</th><th>Expires</th><th aria-label="Key details"></th></tr></thead>
      <tbody>${rows
        .map(
          (key, i) => `<tr data-key-index="${i}">
        <td><button class="key-name" aria-label="Manage ${esc(key.name)}">${keyGlyph(key.name)}
          <span><strong>${esc(key.name)}</strong><code class="muted">${esc(key.prefix)}</code></span>
        </button></td>
        <td>${keyBadge(key)}</td>
        <td><code class="key-profile">${esc(key.profile)}</code></td>
        <td><span class="row key-scope">${keyScope(key)}</span></td>
        <td title="${key.last_used_at ? esc(when(key.last_used_at)) : ''}">${key.last_used_at ? esc(ago(key.last_used_at)) : 'Never'}</td>
        <td title="${key.expires_at ? esc(when(key.expires_at)) : ''}">${key.expires_at ? esc(new Date(key.expires_at * 1000).toLocaleDateString('en-GB', { dateStyle: 'medium' })) : 'Never'}</td>
        <td>${icon('ChevronRight', 17)}</td>
      </tr>`,
        )
        .join('')}</tbody></table></div>`
      : empty('Search', 'No matching keys', 'Choose a different status or clear the search.')
    list.querySelectorAll             ('[data-key-index]').forEach((row) => {
      row.onclick = () => keyDetails(rows[Number(row.dataset.keyIndex)], data)
    })
  }
  tabs.forEach((button, i) => {
    button.onclick = () => {
      selected = i
      draw()
    }
  })
  search.oninput = draw
  draw()
}

// Other screens and the command menu can create a key without changing routes.
async function createKey() {
  const page = state.page
  try {
    const inventory               = await api('keys')
    if (state.page === page) keyForm(inventory)
  } catch (e) {
    if (e.message !== 'login required') toast(e.message, true)
  }
}

function keyForm(data              ) {
  const profiles = [...data.profiles].sort((a, b) => a.name.localeCompare(b.name))
  if (!profiles.length) {
    modal(
      'No profiles available',
      '<p>Set up a profile in <code>config.toml</code> before creating a key.</p>',
    )
    return
  }
  modal(
    'Create API key',
    `<form id="key-form">
    <div class="stack">
      <p class="muted">Give each app its own key to track usage and manage access independently.</p>
      <label class="field">Name<input name="name" id="key-name" placeholder="e.g. n8n workflows" maxlength="64" required autofocus autocomplete="off" pattern=".*\\S.*"></label>
      <label class="field">Access profile<select name="profile" id="key-profile">
        ${profiles.map((p) => `<option value="${esc(p.name)}" ${p.name === 'readonly' ? 'selected' : ''}>${esc(p.name)}</option>`).join('')}
      </select><span id="key-profile-hint" class="muted small"></span></label>
      <div class="key-choices">
        <label class="field">Expires<select name="expiry">
          <option value="0">Never</option><option value="30">In 30 days</option>
          <option value="90">In 90 days</option><option value="365">In 1 year</option>
        </select></label>
        <label class="field">Scope<select name="scope" ${data.cloud ? '' : 'disabled'}>
          <option value="local">Local only</option>${data.cloud ? '<option value="global">Local and Cloud</option>' : ''}
        </select></label>
      </div>
    </div>
    <p id="key-error" role="alert" class="error"></p>
    <div class="modal-actions"><button type="button" data-close class="btn">Cancel</button>
      <button class="btn primary" type="submit" id="key-submit">${icon('KeyRound')} Create key</button></div>
  </form>`,
  )
  const select = $('key-profile')                     
  const hint = () => {
    $('key-profile-hint').textContent = profiles[select.selectedIndex]?.description || ''
  }
  hint()
  select.onchange = hint
  const form = $('key-form')                   
  form.onsubmit = (event) => {
    event.preventDefault()
    const values = new FormData(form)
    const name = String(values.get('name')).trim()
    if (!name) {
      $('key-error').textContent = 'Enter a name for this key.'
      return
    }
    void keySubmit('keys', {
      name,
      profile: values.get('profile'),
      expires_days: Number(values.get('expiry')),
      scope: values.get('scope') || 'local',
    })
  }
  $('key-name').focus()
}

function keyDetails(k          , data              ) {
  const global = k.scope === 'global'
  const changes                                        = []
  if (!k.revoked_at && k.status !== 'revoked') {
    changes.push([
      'rotate',
      'Rotate key',
      'Replace the secret and invalidate the current key immediately. Update any apps that use it.',
      icon('RefreshCw'),
    ])
    if (k.status === 'disabled')
      changes.push(['enable', 'Enable key', 'Allow apps to use this key again.', icon('Play')])
    else if (k.active)
      changes.push([
        'disable',
        'Disable key',
        'Pause access for every app using this key. You can enable it again later.',
        icon('Pause'),
      ])
    if (global || data.cloud)
      changes.push([
        'scope',
        global ? 'Make local' : 'Make global',
        global
          ? 'Stop accepting requests with this key through Cloud. Local access stays the same.'
          : 'Allow requests with this key through your Cloud address from anywhere.',
        global ? icon('Monitor') : icon('Globe'),
      ])
    changes.push([
      'revoke',
      'Revoke key',
      'Permanently block this key. Apps using it will need a new key.',
      icon('Trash2'),
    ])
  }
  modal(
    'Key details',
    `<div class="stack key-details">
    <div class="between wrap"><div class="row">${keyGlyph(k.name)}
      <div><h2>${esc(k.name)}</h2><code class="muted small">${esc(k.prefix)}</code></div>
    </div>${keyBadge(k)}</div>
    <dl>
      <dt>Profile</dt><dd><code>${esc(k.profile)}</code></dd>
      <dt>Scope</dt><dd class="row key-scope">${keyScope(k)}</dd>
      <dt>Created</dt><dd>${esc(when(k.created_at))}</dd>
      <dt>Last used</dt><dd>${k.last_used_at ? esc(when(k.last_used_at)) : 'Never'}</dd>
      <dt>Expires</dt><dd>${k.expires_at ? esc(when(k.expires_at)) : 'Never'}</dd>
      ${k.disabled_at ? `<dt>Disabled</dt><dd>${esc(when(k.disabled_at))}</dd>` : ''}
      ${k.revoked_at ? `<dt>Revoked</dt><dd>${esc(when(k.revoked_at))}</dd>` : ''}
    </dl>
    ${
      changes.length
        ? `<div class="key-controls"><h3>Manage access</h3>${changes
            .map(
              ([action, text, , glyph]) =>
                `<button class="btn ghost ${action === 'revoke' ? 'error' : ''}" id="key-${action}">${glyph}${text}${icon('ChevronRight', 16)}</button>`,
            )
            .join('')}</div>`
        : '<p class="muted">Revoked keys cannot be restored.</p>'
    }
  </div>`,
    'drawer',
  )
  for (const [action, text, description] of changes) {
    $('key-' + action).onclick = () => {
      modal(
        text + '?',
        `<div class="stack key-confirm">
        <div class="row">${keyGlyph(k.name)}<strong>${esc(k.name)}</strong></div>
        <p>${esc(description)}</p>
      </div><p id="key-error" role="alert" class="error"></p>
      <div class="modal-actions"><button class="btn" data-close autofocus>Cancel</button>
        <button id="key-submit" class="btn ${action === 'revoke' ? 'danger' : 'primary'}">${text}</button></div>`,
      )
      $('key-submit').onclick = () => {
        const body = action === 'scope' ? { scope: global ? 'local' : 'global' } : undefined
        void keySubmit('keys/' + encodeURIComponent(k.id) + '/' + action, body, action)
      }
    }
  }
}

async function keySubmit(path        , values         , action            ) {
  const button = $('key-submit')                     
  if (button.disabled) return
  const problem = $('key-error')
  problem.textContent = ''
  button.disabled = true
  try {
    const result = await post(path, values)
    if ($('key-submit') === button) {
      if (action === 'rotate' || !action) keyReceipt(result, !!action)
      else {
        closeModal()
        toast(
          {
            scope: 'Key scope updated',
            enable: 'Key enabled',
            disable: 'Key disabled',
            revoke: 'Key revoked',
          }[action],
        )
      }
    } else if (result.key) {
      toast('The key was issued after the dialog closed. Rotate it to get a new secret.', true)
    }
    if (state.page === 'keys' || state.page === 'start') refresh()
  } catch (e) {
    if (e.message !== 'login required') {
      if (problem.isConnected) problem.textContent = e.message
      else toast(e.message, true)
    }
    button.disabled = false
  }
}

function keyReceipt(data           , rotated         ) {
  const models = data.models || []
  const docs = (path        , text        ) =>
    `<a href="https://docs.subsrelay.com/${path}" target="_blank" rel="noopener noreferrer">${text}</a>`
  modal(
    rotated ? 'API key rotated' : 'API key created',
    `<div class="stack key-receipt">
    <div class="key-warning row">${icon('LockKeyhole', 18)}<p>Save this key now. You won’t be able to see it again.</p></div>
    <div class="field"><strong>API key</strong><div class="key-copy">
      <code id="key-value">${esc(data.key)}</code><button class="btn sm" id="copy-key">${icon('Copy', 15)} Copy</button>
    </div></div>
    <div class="field"><strong>Base URL</strong><div class="key-copy">
      <code>${esc(data.base_url)}</code><button class="btn sm" id="copy-key-url">${icon('Copy', 15)} Copy</button>
    </div></div>
    <div class="field"><strong>Allowed models</strong>${
      models.length
        ? `<select id="key-model" aria-label="Model to use in the test command">${models.map((m) => `<option>${esc(m)}</option>`).join('')}</select>`
        : '<p class="muted">No models match this profile yet. Check Providers.</p>'
    }
    </div>
    <details><summary>Try a request in your terminal</summary>
      <div class="between wrap"><div class="segmented" role="group" aria-label="Shell">
        <button id="key-curl">curl</button><button id="key-ps">PowerShell</button></div>
        <button class="btn sm" id="copy-example">${icon('Copy', 15)} Copy</button></div>
      <pre id="key-example"></pre>
      <p class="small muted">Paste the key when prompted to keep it out of your shell history.</p>
    </details>
    <div class="row wrap">${docs('integrations', 'Integration guides')}${docs('network', 'Connect from Docker')}</div>
  </div><div class="modal-actions"><button class="btn primary" data-close>Done</button></div>`,
    'wide',
  )
  $('copy-key').onclick = () => {
    void copy(data.key)
  }
  $('copy-key-url').onclick = () => {
    void copy(data.base_url)
  }

  // Keep the secret out of command history. Quote server-provided strings as shell literals.
  let windows = /^Win/i.test(navigator.platform)
  const model = $('key-model')                     
  const example = $('key-example')
  const show = (ps         ) => {
    windows = ps
    const quote = (s        ) => "'" + s.replaceAll("'", ps ? "''" : "'\\''") + "'"
    const url = quote(data.base_url + '/chat/completions')
    const body = quote(
      JSON.stringify({ model: model?.value || 'MODEL', messages: [{ role: 'user', content: 'Say hello' }] }),
    )
    // One block in both shells: a terminal runs each pasted line as it arrives, so separate lines would
    // start the prompt early and it would read the rest of the paste as the key. The block's variables
    // end with it.
    example.textContent = ps
      ? `& {
  $secret = Read-Host 'API key' -AsSecureString
  $token = [System.Net.NetworkCredential]::new('', $secret).Password
  (Invoke-RestMethod ${url} -Method Post \`
    -Headers @{ Authorization = "Bearer $token" } \`
    -ContentType 'application/json' -Body ${body}).choices[0].message.content
}`
      : `(
  printf 'API key: '
  read -rs token
  printf '\\n'
  curl ${url} \\
    -H "Authorization: Bearer $token" \\
    -H 'Content-Type: application/json' \\
    -d ${body}
)`
    ;['key-curl', 'key-ps'].forEach((id, i) => {
      $(id).classList.toggle('active', Boolean(i) === ps)
      $(id).setAttribute('aria-pressed', String(Boolean(i) === ps))
    })
  }
  show(windows)
  $('key-curl').onclick = () => show(false)
  $('key-ps').onclick = () => show(true)
  if (model) model.onchange = () => show(windows)
  $('copy-example').onclick = () => {
    void copy(example.textContent || '')
  }
}

;
// logs.ts
// Local request metadata. Logs are filtered by agid, including exact model IDs.
                                                                                       
                   
            
            
                  
               
                
                  
                
                  
                   
                    
                       
                      
                       
                    
                 
                    
                  
 
let logFilters             = {}
let logOffset = 0
let logGeneration = 0
let logTimer                    
const logPageSize = 10

function openLogs(filters             = {}) {
  logFilters = { ...filters }
  logOffset = 0
  closeModal()
  if (state.page === 'logs') refresh()
  else go('logs')
}

function logRequest(offset        , filters            )                                  {
  // Fetch one extra row to distinguish an exact page from a page with more results.
  const params = new URLSearchParams({ offset: String(offset), limit: String(logPageSize + 1) })
  for (const field of ['provider', 'key', 'model']         ) {
    if (filters[field]) params.set(field, filters[field] )
  }
  if (filters.errors) params.set('errors', '1')
  return api('logs?' + params)
}

function logFailure(status        , type        )         {
  switch (status) {
    case 400:
      return 'Invalid request'
    case 401:
      return 'Authentication failed'
    case 403:
      return 'Access denied'
    case 404:
      return 'Resource unavailable'
    case 408:
    case 504:
      return 'Request timed out'
    case 413:
      return 'Request too large'
    case 429:
      return 'Rate limit reached'
    case 502:
      return 'Upstream error'
    case 503:
      return 'Service unavailable'
    default:
      return type ? sentence(type.replace(/[_-]/g, ' ').slice(0, 48)) : 'Request failed'
  }
}

function logStatus(status        ) {
  return pill(String(status || 'Unknown'), !status ? 'neutral' : status >= 400 ? 'err' : 'ok')
}

function logDetails(r            ) {
  const info = (name        , value        ) => `<div><dt>${name}</dt><dd>${value}</dd></div>`
  const stat = (name        , value        ) =>
    `<div><div class="small muted">${name}</div><strong class="mono">${value}</strong></div>`
  const hints                         = {
    400: 'Check the model ID, messages and tool definitions in your app.',
    401: 'Check the API key in your app and the provider’s sign-in status.',
    403: 'Check which models and actions the key’s profile allows.',
    404: 'Check the endpoint and compare the model ID with the list in Providers.',
    408: 'Check your connection and try a shorter request.',
    413: 'Send fewer messages or reduce the input size.',
    429: 'Wait before retrying. Check the provider’s usage limits if this keeps happening.',
    502: 'Check that the provider is ready and try sending a test prompt.',
    503: 'Check the provider’s status and try again in a moment.',
    504: 'Check the provider’s connection and try a shorter request.',
  }
  // Keep long diagnostic output collapsed. Do not repeat likely credentials from upstream errors.
  const diagnostic = (r.error_message || '')
    .replace(
      /(\b(?:authorization|x-api-key|api[_-]?key|token)\b["']?\s*[:=]\s*["']?(?:bearer\s+)?)[^"\s,}]+/gi,
      '$1[redacted]',
    )
    .replace(/\b(?:bearer\s+|sk-|agid_)[\w.~-]{8,}/gi, '[redacted]')
  const failure = r.status >= 400 || r.error_type || diagnostic
  modal(
    'Request details',
    `
    <div class="log-detail stack">
      <header class="between">
        <div class="row">
          ${brand(r.provider, 32)}
          <div><h3>${esc(r.model || 'Unknown model')}</h3><p class="muted">${esc(label(r.provider))}</p></div>
        </div>
        ${logStatus(r.status)}
      </header>
      ${
        failure
          ? `<div class="log-failure">
        <div class="row error strong">${icon('CircleAlert', 18)}${esc(logFailure(r.status, r.error_type))}</div>
        ${hints[r.status] ? `<p>${hints[r.status]}</p>` : ''}
        ${diagnostic || r.error_type ? `<details><summary>Technical details</summary><pre>${esc([r.error_type, diagnostic].filter(Boolean).join('\n'))}</pre></details>` : ''}
      </div>`
          : ''
      }
      <div class="log-stats">
        ${stat('Latency', ms(r.latency_ms))}
        ${stat('First token', ms(r.ttft_ms))}
        ${stat('Est. cost', usd(r.cost_usd))}
      </div>
      <dl class="log-fields">
        ${info('Time', esc(new Date(r.ts).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'medium' })))}
        ${info('Endpoint', `<code>${esc(r.endpoint || '—')}</code>`)}
        ${info('API key', esc(r.key_name || r.key_id || '—'))}
        ${info('Streaming', r.streamed ? 'Yes' : 'No')}
        ${info('Input tokens', num(r.input_tokens))}
        ${info('Output tokens', num(r.output_tokens))}
        ${info('Tool calls', num(r.tool_calls))}
        ${r.id != null ? info('Request ID', `<code>${esc(r.id)}</code>`) : ''}
      </dl>
      <p class="muted small">Estimated cost uses API pricing. Your subscription is billed separately.</p>
      <div class="row wrap">
        ${r.model ? `<button class="btn" id="log-view-model">${icon('ListFilter')}Model logs</button>` : ''}
        ${r.key_id ? `<button class="btn" id="log-view-key">${icon('KeyRound')}Key logs</button>` : ''}
      </div>
    </div>`,
    'drawer',
  )
  if (r.model) $('log-view-model').onclick = () => openLogs({ model: r.model })
  if (r.key_id) $('log-view-key').onclick = () => openLogs({ key: r.key_id })
}

async function loadLogs() {
  window.clearTimeout(logTimer)
  const generation = ++logGeneration
  const [initial, keys] = await Promise.all([
    logRequest(logOffset, logFilters),
    api('keys').catch(() => ({ keys: [] })),
  ])
  if (generation !== logGeneration || state.page !== 'logs') return
  const options = (items                     , selected         ) =>
    [...items]
      .map(
        ([id, name]) =>
          `<option value="${esc(id)}"${selected === id ? ' selected' : ''}>${esc(name)}</option>`,
      )
      .join('')
  const knownKeys = new Map                ()
  const knownProviders = new Map                ()
  for (const item of keys.keys || []) knownKeys.set(item.id, item.name || item.id)
  for (const id of PROVIDERS) knownProviders.set(id, label(id))
  if (logFilters.provider) knownProviders.set(logFilters.provider, label(logFilters.provider))
  if (logFilters.key && !knownKeys.has(logFilters.key)) knownKeys.set(logFilters.key, logFilters.key)
  const suggestions = new Set        ()
  for (const r of initial.rows) {
    if (r.key_id) knownKeys.set(r.key_id, r.key_name || r.key_id)
    if (r.provider) knownProviders.set(r.provider, label(r.provider))
    if (r.model) suggestions.add(r.model)
  }
  if (
    !mount(
      `<div class="logs-root card">
      <form class="logs-filters" id="logs-filters">
        <label class="logs-search">
          ${icon('Search', 17)}
          <input type="search" name="model" list="logs-suggestions" placeholder="Filter by model ID" aria-label="Exact model ID" title="Enter a full model ID" autocomplete="off" spellcheck="false" value="${esc(logFilters.model || '')}">
          <datalist id="logs-suggestions">${[...suggestions].map((id) => `<option value="${esc(id)}"></option>`).join('')}</datalist>
        </label>
        <select name="provider" aria-label="Provider"><option value="">All providers</option>${options(knownProviders, logFilters.provider)}</select>
        <select name="key" aria-label="API key"><option value="">All API keys</option>${options(knownKeys, logFilters.key)}</select>
        <label class="logs-errors"><input type="checkbox" name="errors"${logFilters.errors ? ' checked' : ''}>Errors only</label>
        <button type="button" class="link" id="logs-reset">Reset</button>
      </form>
      <div id="logs-results"></div>
      <div class="between logs-pager">
        <span id="logs-position" role="status" class="muted"></span>
        <div class="row">
          <button class="btn sm" id="logs-prev" aria-label="Previous page">${icon('ChevronLeft', 15)}<span>Previous</span></button>
          <button class="btn sm" id="logs-next" aria-label="Next page"><span>Next</span>${icon('ChevronRight', 15)}</button>
        </div>
      </div>
    </div>`,
      '<button class="btn" id="logs-follow" title="Refresh recent requests every 5 seconds"></button>',
    )
  )
    return
  const form = $('logs-filters')                   
  const root = $('logs-results')
  const prev = $('logs-prev')                     
  const next = $('logs-next')                     
  const reset = $('logs-reset')                     
  const follow = $('logs-follow')                     
  const current = () => generation === logGeneration && state.page === 'logs' && root.isConnected
  const filtered = () => Object.values(logFilters).some(Boolean)
  let sequence = 0
  let live = false
  let searchTimer                    
  function render(data                        ) {
    const rows = data.rows.slice(0, logPageSize)
    const today = new Date().toDateString()
    function row(r            , index        ) {
      const date = new Date(r.ts)
      const clock = date.toLocaleTimeString('en-GB', { hour12: false })
      const day =
        date.toDateString() === today
          ? ''
          : date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
      const model = esc(r.model || 'Unknown model')
      return `<tr data-row="${index}">
        <td class="logs-time mono muted" title="${esc(date.toLocaleString('en-GB'))}">${clock}${day ? `<small>${esc(day)}</small>` : ''}</td>
        <td class="logs-model">
          <div class="row">${brand(r.provider, 21)}
            <div><div class="logs-name">
              <span title="${esc(label(r.provider))} · ${model}">${model}</span>
              ${r.streamed ? `<span class="logs-stream muted" title="Streamed" aria-label="Streamed">${icon('AudioLines', 14)}</span>` : ''}
            </div>${r.status >= 400 ? `<small class="error">${esc(logFailure(r.status, r.error_type))}</small>` : ''}</div>
          </div>
        </td>
        <td class="logs-key"><span title="${esc(r.key_name)}">${esc(r.key_name || '—')}</span></td>
        <td class="logs-status">${logStatus(r.status)}</td>
        <td class="num logs-duration">${ms(r.latency_ms)}</td>
        <td class="num logs-tokens">${num(r.input_tokens)} <span class="muted">/</span> ${num(r.output_tokens)}</td>
        <td class="num logs-cost">${usd(r.cost_usd)}</td>
        <td class="num logs-tools">${r.tool_calls ? num(r.tool_calls) : '–'}</td>
        <td class="logs-open"><button aria-label="Request details for ${model} at ${clock}">${icon('ChevronRight', 16)}</button></td>
      </tr>`
    }
    const emptyState = filtered()
      ? empty('Search', 'No matching requests', 'Check the full model ID or reset your filters.')
      : empty('ScrollText', 'No requests yet', 'Requests from your apps will appear here.')
    root.innerHTML = rows.length
      ? `<table class="logs-table" aria-label="Request log">
      <thead><tr><th>Time</th><th>Model</th><th>API key</th><th>Status</th>
        <th class="num">Latency</th><th class="num">Tokens in / out</th><th class="num">Est. cost</th>
        <th class="num logs-tools">Tools</th><th aria-label="Details"></th></tr></thead>
      <tbody>${rows.map(row).join('')}</tbody></table>`
      : logOffset
        ? empty('ScrollText', 'No older requests', 'Go to the previous page to view newer requests.')
        : emptyState
    root.querySelectorAll                     ('tr[data-row]').forEach((tr, i) => {
      tr.onclick = () => logDetails(rows[i])
    })
    prev.disabled = !logOffset
    next.disabled = data.rows.length <= logPageSize
    reset.hidden = !filtered()
    $('logs-position').textContent = rows.length
      ? `${num(logOffset + 1)}–${num(logOffset + rows.length)} · Page ${num(1 + logOffset / logPageSize)}`
      : '0 requests'
  }

  function schedule() {
    window.clearTimeout(logTimer)
    if (live && current())
      logTimer = window.setTimeout(() => {
        if (!current() || !live) return
        if (
          document.hidden ||
          document.querySelector('dialog[open]') ||
          root.contains(document.activeElement)
        )
          schedule()
        else request(true)
      }, 5000)
  }
  function setLive(value         ) {
    live = value
    follow.setAttribute('aria-pressed', String(live))
    follow.innerHTML = live ? icon('Pause', 16) + 'Pause updates' : icon('Radio', 16) + 'Live updates'
    schedule()
  }
  async function request(background = false) {
    if (!current()) return
    const stamp = ++sequence
    window.clearTimeout(logTimer)
    root.setAttribute('aria-busy', 'true')
    if (!background) {
      next.disabled = prev.disabled = true
      $('logs-position').textContent = 'Loading requests…'
    }
    try {
      const response = await logRequest(logOffset, logFilters)
      if (stamp === sequence && current()) render(response)
    } catch (error) {
      if (stamp !== sequence || !current() || (error         ).message === 'login required') return
      setLive(false)
      if (background) toast('Live updates paused. Refresh to try again.', true)
      else {
        root.innerHTML = empty(
          'CircleAlert',
          'Could not load requests',
          'Refresh to try again or change the filters.',
        )
        reset.hidden = !filtered()
        prev.disabled = !logOffset
        $('logs-position').textContent = 'Load failed'
      }
    } finally {
      if (stamp === sequence && current()) {
        root.removeAttribute('aria-busy')
        schedule()
      }
    }
  }
  function apply() {
    window.clearTimeout(searchTimer)
    if (!current()) return
    const values = new FormData(form)
    logFilters = {
      provider: String(values.get('provider') || ''),
      model: String(values.get('model') || '').trim(),
      key: String(values.get('key') || ''),
      errors: values.has('errors'),
    }
    logOffset = 0
    request()
  }
  form.onsubmit = (event) => {
    event.preventDefault()
    apply()
  }
  form.oninput = (event) => {
    if ((event.target                    ).name !== 'model') return
    window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(apply, 300)
  }
  form.onchange = (event) => {
    if ((event.target                    ).name !== 'model') apply()
  }
  reset.onclick = () => {
    form.querySelectorAll                                      ('select,input').forEach((el) => {
      if (el instanceof HTMLInputElement && el.type === 'checkbox') el.checked = false
      else el.value = ''
    })
    apply()
  }
  function page(direction        ) {
    setLive(false)
    logOffset = Math.max(0, logOffset + direction * logPageSize)
    request()
    form.scrollIntoView({ block: 'nearest' })
  }
  next.onclick = () => page(1)
  prev.onclick = () => page(-1)
  follow.onclick = () => {
    setLive(!live)
    if (live) {
      logOffset = 0
      request()
    }
  }
  setLive(false)
  render(initial)
}

;
// marks.ts
// Provider marks from portal/src/Flow.tsx. OpenRouter via Simple Icons (CC0).
const providerMarks                         = {
  'claude-code':
    '<svg aria-hidden="true" viewBox="0 0 26 26" fill="var(--p-icon-claude)"><path transform="rotate(0 13 13)" d="M11.3 13 12.3 2l1.63 -.35L14.4 13Z"/><path transform="rotate(22.5 13 13)" d="M11.3 13 12.3 4l1.63 -.35L14.4 13Z"/><path transform="rotate(45 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(67.5 13 13)" d="M11.3 13 12.3 4l1.63 -.35L14.4 13Z"/><path transform="rotate(90 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(112.5 13 13)" d="M11.3 13 12.3 3l1.63 -.35L14.4 13Z"/><path transform="rotate(135 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(157.5 13 13)" d="M11.3 13 12.3 4l1.63 -.35L14.4 13Z"/><path transform="rotate(180 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(202.5 13 13)" d="M11.3 13 12.3 3l1.63 -.35L14.4 13Z"/><path transform="rotate(225 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(247.5 13 13)" d="M11.3 13 12.3 3l1.63 -.35L14.4 13Z"/><path transform="rotate(270 13 13)" d="M11.3 13 12.3 2l1.63 -.35L14.4 13Z"/><path transform="rotate(292.5 13 13)" d="M11.3 13 12.3 4l1.63 -.35L14.4 13Z"/><path transform="rotate(315 13 13)" d="M11.3 13 12.3 1l1.63 -.35L14.4 13Z"/><path transform="rotate(337.5 13 13)" d="M11.3 13 12.3 3l1.63 -.35L14.4 13Z"/></svg>',
  codex:
    '<svg aria-hidden="true" viewBox="0 0 32 32" stroke="currentColor" fill="none" stroke-width="1.85" stroke-linejoin="round" stroke-linecap="round" ><path transform="rotate(0,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(60,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(120,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(180,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(240,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(300,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/></svg>',
  chatgpt:
    '<svg aria-hidden="true" viewBox="0 0 32 32" stroke="currentColor" fill="none" stroke-width="1.85" stroke-linejoin="round" stroke-linecap="round" ><path transform="rotate(0,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(60,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(120,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(180,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(240,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/><path transform="rotate(300,16,16)" d="M21.6 5.5A7.5 7.5 0 0 0 8.3 10.2v8.5l7.7 4.45 3.9-2.25"/></svg>',
  antigravity:
    '<svg aria-hidden="true" viewBox="0 0 24 24"><defs><linearGradient id="gem" x1=".18" y1=".1" x2=".72" y2=".85"><stop stop-color="var(--p-icon-gemini)" /><stop offset=".26" stop-color="var(--p-icon-gemini1)" /><stop offset=".47" stop-color="var(--p-icon-gemini2)" /><stop offset=".7" stop-color="var(--p-icon-gemini3)" /><stop offset="1" stop-color="var(--p-icon-gemini4)" /></linearGradient></defs><path fill="url(#gem)" d="M12 0C13.1 7.4 16.6 10.9 24 12 16.6 13.1 13.1 16.6 12 24 10.9 16.6 7.4 13.1 0 12 7.4 10.9 10.9 7.4 12 0Z" /></svg>',
  openrouter:
    '<svg aria-hidden="true" fill="currentColor" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg"><path d="M16.778 1.844v1.919q-.569-.026-1.138-.032-.708-.008-1.415.037c-1.93.126-4.023.728-6.149 2.237-2.911 2.066-2.731 1.95-4.14 2.75-.396.223-1.342.574-2.185.798-.841.225-1.753.333-1.751.333v4.229s.768.108 1.61.333c.842.224 1.789.575 2.185.799 1.41.798 1.228.683 4.14 2.75 2.126 1.509 4.22 2.11 6.148 2.236.88.058 1.716.041 2.555.005v1.918l7.222-4.168-7.222-4.17v2.176c-.86.038-1.611.065-2.278.021-1.364-.09-2.417-.357-3.979-1.465-2.244-1.593-2.866-2.027-3.68-2.508.889-.518 1.449-.906 3.822-2.59 1.56-1.109 2.614-1.377 3.978-1.466.667-.044 1.418-.017 2.278.02v2.176L24 6.014Z"/></svg>',
  ollama:
    '<svg aria-hidden="true" viewBox="0 0 28 28" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" ><path d="M7 10C5 6 6 1 7.9 1.1c1.7-.2 2.7 3.1 2.7 5.5 1.8-.6 5-.6 6.8 0 0-2.4 1-5.7 2.7-5.5C22 1 23 6 21 10c2 1.7 3 4.5 2.5 7.2.8 3.9-2.7 7.8-9.5 7.8s-10.3-3.9-9.5-7.8C4 14.5 5 11.7 7 10Z" /><ellipse cx="14" cy="19.4" rx="5" ry="3.65" /><path d="M9 14h.1m9.8 0h.1M13 18.4h2L14 19v1" stroke-width="2.2" /></svg>',
}

;
// overview.ts
                
                  
                      
                       
                  
                
 
                                                        
                                                                                                      
let graphMetric                        = 'requests'
let graphProvider = ''
const totalTokens = (s                                                 ) => s.input_tokens + s.output_tokens
const dailySum = (records         ) =>
  records.reduce(
    (s, p) => ({
      requests: s.requests + p.requests,
      input_tokens: s.input_tokens + p.input_tokens,
      output_tokens: s.output_tokens + p.output_tokens,
      errors: s.errors + p.errors,
      cost_usd: s.cost_usd + p.cost_usd,
    }),
    { requests: 0, input_tokens: 0, output_tokens: 0, errors: 0, cost_usd: 0 },
  )
// Shape-preserving Hermite tangents prevent artificial peaks between observations.
function curve(values          , max        , width        , height        , min = 0) {
  const dx = width / (values.length - 1)
  const y = values.map((v) => height - ((v - min) * height) / (max - min || 1))
  const slopes = y.map((v, i) => {
    if (i === 0) return y[1] - v
    if (i === y.length - 1) return v - y[i - 1]
    const a = v - y[i - 1],
      b = y[i + 1] - v
    return a * b <= 0 ? 0 : (2 * a * b) / (a + b)
  })
  return (
    'M0 ' +
    y[0] +
    y
      .slice(1)
      .map(
        (v, i) =>
          `C${(i + 0.34) * dx} ${y[i] + slopes[i] / 3} ${(i + 0.66) * dx} ${v - slopes[i + 1] / 3} ${(i + 1) * dx} ${v}`,
      )
      .join('')
  )
}
function overviewMetrics(s               , days           ) {
  function tile(
    key        ,
    title        ,
    glyph        ,
    value        ,
    note        ,
    series          ,
    tint        ,
  ) {
    const trace =
      series.length > 1 && series.some(Boolean)
        ? curve(series, Math.max(...series), 100, 35, Math.min(...series) * 0.94)
        : ''
    return `<article class="stat card" style="--trace:${tint}">
      <h2>${icon(glyph, 17)}${title}</h2>
      <div class="stat-inner"><strong class="mono">${value}</strong>${
        trace
          ? `<svg viewBox="-2 -3 104 50" preserveAspectRatio="none" aria-hidden="true">
        <defs><linearGradient id="fill-${key}" x1="0" x2="0" y1="0" y2="1"><stop stop-color="var(--trace)" stop-opacity=".21"/><stop offset="1" stop-color="var(--trace)" stop-opacity="0"/></linearGradient></defs>
        <path d="${trace} L100 46H0Z" fill="url(#fill-${key})"/>
        <path d="${trace}" stroke="var(--trace)" fill="none" stroke-width="1.65" stroke-linecap="round" vector-effect="non-scaling-stroke"/>
      </svg>`
          : ''
      }</div>
      <div class="stat-meta muted">${note}</div>
    </article>`
  }
  const rate = s.requests ? (s.errors / s.requests) * 100 : 0
  return `<section class="metrics" aria-label="Totals">
    ${tile(
      'req',
      'Total requests',
      'ArrowLeftRight',
      num(s.requests),
      `${num(s.requests - s.errors)} successful`,
      days.map((t) => t.requests),
      color('claude-code'),
    )}
    ${tile('tok', 'Total tokens', 'Layers', compact(totalTokens(s)), `${compact(s.input_tokens)} in <span>·</span> ${compact(s.output_tokens)} out`, days.map(totalTokens), color('antigravity'))}
    ${tile(
      'cost',
      'Estimated cost',
      'CircleDollarSign',
      usd(s.cost_usd),
      '<span title="Equivalent API cost. Subscriptions are not billed per token.">API equivalent</span>',
      days.map((t) => t.cost_usd),
      color('openrouter'),
    )}
    ${tile(
      'rate',
      'Error rate',
      'Activity',
      s.requests ? rate.toFixed(2) + '%' : '–',
      s.errors
        ? `<button id="failed-logs">${num(s.errors)} failed requests ${icon('ArrowUpRight', 13)}</button>`
        : 'No failures',
      days.map((t) => (t.requests ? (t.errors * 100) / t.requests : 0)),
      rate >= 5 ? 'var(--danger)' : color('codex'),
    )}
  </section>`
}
function recentRequests(rows              ) {
  return `<section class="card recent">
    <div class="between overview-heading"><h2>Recent requests</h2>
      <button class="link" id="all-logs">View logs ${icon('ArrowRight', 16)}</button></div>
    ${
      !rows.length
        ? empty(
            'ScrollText',
            'No requests yet',
            'Once an app calls your endpoint, its recent requests will appear here.',
          )
        : `<div class="table-wrap"><table><thead><tr><th>Model</th><th>API key</th><th>Status</th><th>Latency</th><th>Tokens</th><th>Time</th><th></th></tr></thead>
      <tbody>${rows
        .map(
          (r, i) => `<tr data-recent="${i}">
        <td><button>${brand(r.provider, 20)}<span>${esc(r.model || 'Unknown model')}</span></button></td>
        <td>${esc(r.key_name || '–')}</td>
        <td>${pill(String(r.status) + (r.status >= 400 ? ' Error' : ' OK'), r.status >= 400 ? 'err' : 'ok')}</td>
        <td class="mono">${ms(r.latency_ms)}</td><td class="mono">${num(totalTokens(r))}</td>
        <td class="muted" title="${esc(when(r.ts / 1000))}">${esc(ago(r.ts / 1000))}</td>
        <td>${icon('ChevronRight', 16)}</td></tr>`,
        )
        .join('')}</tbody></table></div>`
    }
    </section>`
}
async function loadOverview() {
  const count = state.days,
    epoch = pageLoad
  const [d, logs] = await Promise.all([
    api('overview?days=' + count),
    api('logs?limit=5').catch((e) => {
      if (e.message === 'login required') throw e
      return null
    }),
  ])
  if (state.page !== 'overview' || epoch !== pageLoad) return
  const account = d.account,
    summary                = d.summary,
    points          = d.series || []
  if (account) updateAccount(account)
  const days = Array.from({ length: count }, (_, i) => {
    const start = new Date(d.since + 'T12:00:00')
    start.setDate(start.getDate() + i)
    const day = [start.getFullYear(), start.getMonth() + 1, start.getDate()]
      .map((x) => String(x).padStart(2, '0'))
      .join('-')
    return {
      name: start.toLocaleDateString('en-US', { month: 'short', day: 'numeric' }),
      rows: points.filter((p) => p.day === day),
    }
  })
  const providers = [...new Set(points.map((p) => p.provider))]
  if (!providers.includes(graphProvider)) graphProvider = ''
  const notice = account?.problem
    ? `<div class="card pad error" role="alert"><strong>Requests paused</strong><p>${esc(account.problem)}</p>
    ${account.checkin_error ? `<p>Last check-in failed. ${esc(account.checkin_error)}</p>` : ''}
    <a href="#start">Review setup</a></div>`
    : ''
  if (
    !mount(`<div class="stack overview">${notice}
    ${overviewMetrics(
      summary,
      days.map((d) => dailySum(d.rows)),
    )}
    <div class="chart-pair">
      <section class="card trend">
        <div class="between overview-heading"><h2>Activity</h2>
          <div class="segmented" aria-label="Chart metric" role="group"><button id="show-requests">Requests</button><button id="show-tokens">Tokens</button></div>
        </div>
        <div id="trend-body"></div>
        <footer class="latencies">${[
          ['Median latency', summary.p50_latency_ms],
          ['P95 latency', summary.p95_latency_ms],
          ['First token', summary.p50_ttft_ms],
        ]
          .map(
            ([title, value]) =>
              `<div title="${title === 'First token' ? 'Median time to first token for streamed requests' : title}"><span>${title}</span><span class="mono">${ms(Number(value))}</span></div>`,
          )
          .join('')}</footer>
      </section>
      <section class="card share"><div class="between overview-heading"><h2>By provider</h2><a class="btn ghost square sm" href="#providers" aria-label="Open providers">${icon('ArrowUpRight', 17)}</a></div>
        <div id="distribution"></div></section>
    </div>
    ${logs ? recentRequests(logs.rows || []) : '<div class="card pad">Could not load recent requests. <a href="#logs">Open logs</a></div>'}
  </div>`)
  )
    return
  $('failed-logs')?.addEventListener('click', () => openLogs({ errors: true }))
  $('all-logs')?.addEventListener('click', () => openLogs())
  document
    .querySelectorAll             ('[data-recent]')
    .forEach((row) => (row.onclick = () => logDetails(logs.rows[Number(row.dataset.recent)])))
  function paint() {
    const isTokens = graphMetric === 'tokens'
    const measure = (d         ) => (isTokens ? totalTokens(d) : d.requests)
    const total = measure(summary)
    for (const key of ['requests', 'tokens']) {
      const el = $('show-' + key)
      el.classList.toggle('active', key === graphMetric)
      el.setAttribute('aria-pressed', String(key === graphMetric))
    }
    if (!total) {
      $('trend-body').innerHTML = empty(
        'ChartSpline',
        'No ' + graphMetric + ' in this period',
        'Try a longer date range or send a request from an app.',
      )
      $('distribution').innerHTML = empty(
        'Blocks',
        'No activity',
        'Usage by provider appears after your first request.',
      )
      return
    }
    const shares = providers
      .map((provider) => ({
        provider,
        value: measure(dailySum(points.filter((p) => p.provider === provider))),
      }))
      .sort((a, b) => b.value - a.value)
    let offset = 0
    const donut = shares
      .map(({ provider, value }) => {
        const frac = (value / total) * 100,
          gap = shares.length === 1 ? 0 : Math.min(0.95, frac * 0.25)
        const html = `<circle cx="80" cy="80" r="68" fill="none" pathLength="100" stroke="${color(provider)}" stroke-width="18" stroke-dasharray="${frac - gap} ${100 - frac + gap}" stroke-dashoffset="${-offset - gap / 2}" opacity="${graphProvider && provider !== graphProvider ? 0.22 : 1}"/>`
        offset += frac
        return html
      })
      .join('')
    const renderLegend = () =>
      shares
        .map(
          (
            { provider, value },
            i,
          ) => `<button class="provider-share" data-share="${i}" aria-pressed="${provider === graphProvider}" title="Filter activity by ${esc(label(provider))}">
        <i style="background:${color(provider)}"></i>${brand(provider, 17)}<span>${esc(label(provider))}</span><span class="mono">${isTokens ? compact(value) : num(value)}</span><span class="mono muted">${((value / total) * 100).toFixed(1)}%</span></button>`,
        )
        .join('')
    $('distribution').innerHTML =
      `<div class="ring"><svg aria-hidden="true" viewBox="0 0 160 160">${donut}</svg>
      <div><strong class="mono">${isTokens ? compact(total) : num(total)}</strong><span>Total ${graphMetric}</span></div></div><div class="share-list">${renderLegend()}</div>`
    $('distribution')
      .querySelectorAll             ('[data-share]')
      .forEach(
        (button, i) =>
          (button.onclick = () => {
            graphProvider = graphProvider === shares[i].provider ? '' : shares[i].provider
            paint()
            $('distribution').querySelectorAll             ('[data-share]')[i].focus({ preventScroll: true })
          }),
      )
    const vals = days.map((day) =>
      measure(dailySum(day.rows.filter((r) => !graphProvider || r.provider === graphProvider))),
    )
    const highest = Math.max(...vals, 1),
      order = 10 ** Math.floor(Math.log10(highest / 4))
    // Whole-number steps: requests and tokens are counts, so the axis never reads 3.75 or 12.5.
    const step = Math.max(
      1,
      [1, 1.25, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]
        .map((n) => n * order)
        .find((n) => n >= highest / 4 && Number.isInteger(n)) || Math.ceil(highest / 4),
    )
    const top = step * 4
    const stroke = graphProvider ? color(graphProvider) : 'var(--signal)'
    const line = vals.length > 1 ? curve(vals, top, 800, 220) : ''
    const x = (n        ) => (vals.length === 1 ? 50 : (n * 100) / (vals.length - 1))
    const y = (n        ) => (1 - vals[n] / top) * 100
    const ticks = Array.from({ length: Math.min(vals.length, innerWidth < 550 ? 4 : 6) }, (_, i) => i)
    const fmt = (n        ) => (n >= 10000 ? compact(n) : num(n))
    $('trend-body').innerHTML =
      `<div class="plot" tabindex="0" role="slider" aria-label="Daily ${graphMetric} · use arrow keys" aria-valuemin="1" aria-valuemax="${count}" aria-valuenow="${count}" aria-valuetext="${days[count - 1].name}, ${num(vals[count - 1])}" style="--stroke:${stroke}">
      ${[0, 1, 2, 3, 4].map((i) => `<div class="gridline" style="top:${i * 25}%"><span>${fmt(step * (4 - i))}</span></div>`).join('')}
      ${
        line
          ? `<svg class="curve" viewBox="0 0 800 220" preserveAspectRatio="none" aria-hidden="true">
        <defs><linearGradient id="volume" x1="0" y1="0" x2="0" y2="1"><stop stop-color="var(--stroke)" stop-opacity=".25"/><stop offset="1" stop-color="var(--stroke)" stop-opacity=".012"/></linearGradient></defs>
        <path d="${line} L800 220H0Z" fill="url(#volume)"/>
        <path d="${line}" fill="none" stroke="var(--stroke)" stroke-width="2.7" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke"/>
      </svg>`
          : `<div class="one-day" style="height:${100 - y(0)}%"></div>`
      }
      <div class="latest" style="left:${x(count - 1)}%;top:${y(count - 1)}%"></div>
      ${ticks
        .map((i) => {
          const j = Math.round((i * (vals.length - 1)) / (ticks.length - 1 || 1))
          return `<span class="tick" style="left:${x(j)}%">${days[j].name}</span>`
        })
        .join('')}
      <div id="cursor" hidden><div class="latest"></div><div id="graph-tip"></div></div>
    </div>`
    const plot = $('trend-body').querySelector             ('.plot') 
    let index = count - 1
    function highlight(i        ) {
      index = Math.max(0, Math.min(i, count - 1))
      $('cursor').hidden = false
      $('cursor').style.left = x(index) + '%'
      $('cursor').querySelector             ('.latest') .style.top = y(index) + '%'
      const tip = $('graph-tip')
      tip.style.left = x(index) > 55 ? 'auto' : '10px'
      tip.style.right = x(index) > 55 ? '10px' : 'auto'
      tip.innerHTML = `<strong>${days[index].name}</strong>${providers
        .filter((p) => !graphProvider || graphProvider === p)
        .map(
          (p) =>
            `<div class="between"><span>${esc(label(p))}</span><span class="mono">${num(measure(dailySum(days[index].rows.filter((r) => r.provider === p))))}</span></div>`,
        )
        .join('')}<div class="between"><b>Total</b><span class="mono">${num(vals[index])}</span></div>`
      plot.setAttribute('aria-valuenow', String(index + 1))
      plot.setAttribute('aria-valuetext', days[index].name + ', ' + num(vals[index]))
    }
    plot.onpointermove = (e) =>
      highlight(
        Math.round(((e.clientX - plot.getBoundingClientRect().left) / plot.clientWidth) * (count - 1)),
      )
    plot.onpointerleave = plot.onblur = () => {
      $('cursor').hidden = true
    }
    plot.onfocus = () => highlight(index)
    plot.onkeydown = (e) => {
      if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key)) {
        e.preventDefault()
        highlight(
          e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? count - 1
              : index + (['ArrowLeft', 'ArrowDown'].includes(e.key) ? -1 : 1),
        )
      } else if (e.key === 'Escape') $('cursor').hidden = true
    }
  }
  $('show-requests').onclick = () => {
    graphMetric = 'requests'
    paint()
  }
  $('show-tokens').onclick = () => {
    graphMetric = 'tokens'
    paint()
  }
  paint()
}

;
// providers.ts
                         
              
                  
                
                   
                        
                     
                  
                 
 
                        
                            
                                            
                                                                           
                
                   
 

function providerBadge(p               ) {
  if (!p.enabled) return pill('Not set up')
  if (p.ready) return pill('Ready', 'ok')
  if (p.too_old) return pill('Update needed', 'warn')
  if (p.signed_in || p.check_failed) return pill('Not ready', 'err')
  return pill('Sign in', 'warn')
}

function providerCredits(data              ) {
  const key = data.openrouter_key
  if (!key) return ''
  const money = (n        ) => (n ? usd(n) : '$0.00')
  return `<section class="provider-box">
    <div class="between wrap"><h3>OpenRouter credits</h3><span class="muted">${key.is_free_tier ? 'Free tier' : 'Paid account'}</span></div>
    <p class="mono">${money(key.usage)}${key.limit != null ? ' of ' + money(key.limit) : ''} used</p>
    ${key.limit > 0 ? `<progress aria-label="OpenRouter credit usage" max="${Number(key.limit)}" value="${Math.min(key.usage, key.limit)}"></progress>` : ''}
  </section>`
}

async function loadProviders() {
  const epoch = pageLoad
  const data               = await api('providers')
  if (state.page !== 'providers' || pageLoad !== epoch) return
  const names = [...new Set([...data.providers.map((p) => p.name), ...data.models.map((m) => m.provider)])]
  const actions = `<button class="btn primary" id="provider-manage" aria-label="Manage providers">${icon('SlidersHorizontal')} <span>Manage<span class="manage-label"> providers</span></span></button>`
  const cards = data.providers
    .map((p, i) => {
      const count = data.models.filter((m) => m.provider === p.name).length
      const hint = !p.enabled
        ? 'Set up'
        : !p.ready
          ? 'View details'
          : count + (count === 1 ? ' model' : ' models')
      return `<button class="card provider-item" data-provider-index="${i}" aria-haspopup="dialog">
      <span class="between wrap">${brand(p.name, 32)}${providerBadge(p)}</span>
      <strong>${esc(label(p.name))}</strong>
      <span class="between muted">${hint}${icon('ChevronRight', 16)}</span>
    </button>`
    })
    .join('')
  if (
    !mount(
      `<div class="stack provider-page">
    ${
      cards
        ? `<section class="provider-grid" aria-label="Provider status">${cards}</section>`
        : `<div class="card">${empty('Server', 'No providers configured', 'Open Manage providers for the local setup command.')}</div>`
    }
    ${!data.providers.some((p) => p.name === 'openrouter') ? providerCredits(data) : ''}
    <section class="card provider-models">
      <div class="between wrap provider-tools">
        <h2 class="row">Available models <span class="mono" id="provider-count" aria-live="polite"></span></h2>
        <div class="row wrap">
          <label class="provider-search">${icon('Search', 16)}<input id="provider-query" type="search" placeholder="Search models" aria-label="Search models" autocomplete="off"></label>
          <select id="provider-filter" aria-label="Filter by provider">
            <option value="">All providers</option>${names.map((n) => `<option value="${esc(n)}">${esc(label(n))}</option>`).join('')}
          </select>
        </div>
      </div>
      <div id="provider-results"></div>
    </section>
  </div>`,
      actions,
    )
  )
    return
  $('provider-manage').onclick = () => providerSetup(data)
  document.querySelectorAll                   ('[data-provider-index]').forEach((button) => {
    button.onclick = () => providerDetails(data, data.providers[Number(button.dataset.providerIndex)])
  })
  const search = $('provider-query')                    
  const select = $('provider-filter')                     
  const list = $('provider-results')
  function draw() {
    const query = search.value.toLowerCase().trim()
    const rows = data.models.filter(
      (m) =>
        (!select.value || m.provider === select.value) &&
        [m.id, m.provider, label(m.provider)].some((s) => s.toLowerCase().includes(query)),
    )
    $('provider-count').textContent = num(rows.length)
    list.innerHTML = rows.length
      ? `<div class="table-wrap"><table class="provider-table">
      <thead><tr><th>Model ID</th><th>Provider</th><th aria-label="Copy model ID"></th></tr></thead>
      <tbody>${rows
        .map(
          (m, i) =>
            `<tr><td><code>${esc(m.id)}</code><span class="provider-mobile muted">${esc(label(m.provider))}</span></td>
          <td><button class="row" data-provider-detail="${i}">${brand(m.provider, 19)} ${esc(label(m.provider))}</button></td>
          <td><button class="btn ghost square sm" data-provider-copy="${i}" title="Copy model ID" aria-label="Copy ${esc(m.id)}">${icon('Copy', 16)}</button></td>
        </tr>`,
        )
        .join('')}</tbody>
    </table></div>`
      : select.value || query
        ? empty('Search', 'No matching models', 'Try a different model ID or provider.')
        : empty('Box', 'No models available', 'Set up a provider and refresh this page to see its models.')
    list.querySelectorAll                   ('[data-provider-copy]').forEach((button) => {
      button.onclick = () => {
        void copy(rows[Number(button.dataset.providerCopy)].id)
      }
    })
    list.querySelectorAll                   ('[data-provider-detail]').forEach((button) => {
      const provider = data.providers.find(
        (p) => p.name === rows[Number(button.dataset.providerDetail)].provider,
      )
      if (!provider) button.disabled = true
      else button.onclick = () => providerDetails(data, provider)
    })
  }
  draw()
  search.oninput = select.onchange = draw
}

function providerSetup(data              ) {
  modal(
    'Manage providers',
    `<div class="stack provider-pane">
    <p>Run this command in a terminal on this machine to add, remove or sign in to providers.</p>
    <div class="provider-command between wrap"><code>agid providers</code>
      <button class="btn sm" id="provider-copy-cli">${icon('Copy', 15)} Copy</button></div>
    <p class="muted">When you finish, refresh this page to check connections and reload your model list.</p>
    <div class="provider-box"><h3 class="row">${icon('Server')} Local server</h3>
      <dl><dt>Listening on</dt><dd><code>${esc(data.listen)}</code></dd>
        <dt>Workspace</dt><dd><code>${esc(data.workspace)}</code></dd></dl></div>
    </div><div class="modal-actions"><button class="btn" data-close>Close</button>
      <button id="provider-check" class="btn primary">${icon('RefreshCw')} Refresh providers</button></div>`,
  )
  $('provider-copy-cli').onclick = () => {
    void copy('agid providers')
  }
  $('provider-check').onclick = () => {
    closeModal()
    refresh()
  }
}

function providerDetails(data              , p               ) {
  const models = data.models.filter((m) => m.provider === p.name)
  const detail = p.detail || (!p.enabled ? 'Use the local setup command to connect this provider.' : '')
  modal(
    'Provider details',
    `<div class="stack provider-pane">
    <div class="between wrap"><div class="row">${brand(p.name, 32)}<h2>${esc(label(p.name))}</h2></div>${providerBadge(p)}</div>
    ${p.version ? `<div class="row muted">Version <code>${esc(p.version)}</code></div>` : ''}
    ${detail ? `<p class="muted">${esc(detail)}</p>` : ''}
    ${p.name === 'openrouter' ? providerCredits(data) : ''}
    <div id="provider-test" hidden></div>
    ${
      models.length
        ? `<section><h3>Model IDs</h3><div class="provider-ids">${models
            .map(
              (m, i) =>
                `<button class="between" data-copy-id="${i}" aria-label="Copy ${esc(m.id)}"><code>${esc(m.id)}</code>${icon('Copy', 15)}</button>`,
            )
            .join('')}</div></section>`
        : ''
    }
    <button class="btn ${p.enabled && p.ready ? '' : 'primary'}" id="provider-connect">${icon('SquareTerminal')} ${p.enabled ? 'Manage providers' : 'Set up provider'}</button>
  </div>`,
    'drawer',
  )
  $('provider-connect').onclick = () => providerSetup(data)
  document.querySelectorAll                   ('[data-copy-id]').forEach((button) => {
    button.onclick = () => {
      void copy(models[Number(button.dataset.copyId)].id)
    }
  })
  if (p.enabled && p.ready) void providerTest(p.name, $('provider-test'))
}

// The provider catalog includes non-agent backends. Only expose a test if agid supports it.
async function providerTest(name        , host             ) {
  host.hidden = false
  host.innerHTML = '<p class="muted small" role="status">Checking test availability…</p>'
  try {
    const start = await api('start')
    if (!host.isConnected) return
    if (!start.agents.some((a) => a.name === name && a.testable)) {
      host.hidden = true
      return
    }
    host.innerHTML = `<div class="provider-box">
      <h3>Test connection</h3>
      <p class="muted">Send a short prompt to ${esc(label(name))} using the read-only profile. Provider usage limits apply.</p>
      <button class="btn" id="provider-test-btn">${icon('Send', 15)} Send test prompt</button>
      <div role="status"></div></div>`
    const button = $('provider-test-btn')                     
    const result = host.querySelector             ('[role="status"]') 
    button.onclick = async () => {
      button.disabled = true
      result.className = 'muted'
      result.textContent = 'Waiting for a reply…'
      try {
        const r = await post('providers/' + encodeURIComponent(name) + '/test')
        if (!r.ok) throw new Error(sentence(r.error) || 'The provider did not reply.')
        result.className = 'success'
        result.textContent = `Replied “${r.reply}” in ${Number(r.seconds).toFixed(1)} s.`
      } catch (e) {
        result.className = 'error'
        result.textContent = e.message
      } finally {
        button.disabled = false
      }
    }
  } catch (e) {
    host.textContent = 'Could not check test availability. Reopen this panel to retry.'
  }
}

;
// settings.ts
let settingsRevision = 0

async function loadSettings() {
  const revision = ++settingsRevision
  // A missing uninstall facility must never block normal settings.
  const [d, plan] = await Promise.all([
    api('settings'),
    api('uninstall').catch((err) => ({ problem: err.message })),
  ])
  if (state.page !== 'settings' || revision !== settingsRevision) return
  const startup = d.start_at_login
  function heading(glyph        , title        , extra = '') {
    return `<div class="between wrap settings-heading"><h2>${glyph}${title}</h2>${extra}</div>`
  }
  function command(id        , value        ) {
    return `<div class="settings-command"><code>${esc(value)}</code><button class="btn ghost square" data-settings-copy="${esc(value)}" aria-label="Copy ${id}" title="Copy ${id}">${icon('Copy', 16)}</button></div>`
  }
  function startText(on         ) {
    return on
      ? 'SubsRelay starts in the background when you sign in to this computer.'
      : 'Start SubsRelay manually with <code>agid serve</code> after you sign in.'
  }
  function passwordState() {
    return `${heading(icon('LockKeyhole', 19), 'Dashboard password', d.password_set ? pill('Set', 'ok') : pill('Not set'))}
      <p class="muted">${d.password_set ? 'Sign in with a password or a one-time link from this computer.' : 'Set a password to sign in from your browser without a one-time link.'}</p>
      <div class="row wrap settings-pw-actions">
        <button id="settings-password" class="btn ${d.password_set ? '' : 'primary'}">${d.password_set ? 'Change' : 'Set'} password</button>
        ${d.password_set ? '<button id="settings-remove" class="btn ghost error">Remove password</button>' : ''}
      </div>`
  }
  if (
    !mount(`<div class="settings-grid">
      <div class="stack">
        <section class="card pad settings-panel">
          ${heading(icon('FolderOpen', 20), 'Working folder')}
          <p class="muted">Agents run here unless a key’s profile specifies a different folder.</p>
          <form id="settings-folder">
            <div class="settings-input-row">
              <input aria-label="Working folder" id="settings-path" class="mono" type="text" autocomplete="off" spellcheck="false" required value="${esc(d.workspace)}" ${d.local ? '' : 'readonly'}>
              ${d.local ? '<button class="btn" id="settings-save" type="submit" disabled>Save folder</button>' : ''}
            </div>
            <p class="small muted">Changing folders ends access to sessions in the previous folder.</p>
            ${d.local ? '' : `<p class="small muted">Network access is enabled. Set <code>workspace</code> in <code>${esc(d.config_file)}</code> on this computer and restart SubsRelay.</p>`}
            <p class="error" id="settings-folder-result" role="alert"></p>
          </form>
          ${
            startup?.available
              ? `<div class="settings-sub">
            <div class="between">
              <div><h3 id="settings-start-label">Start at login</h3><p id="settings-start-description" class="muted">${startText(startup.on)}</p></div>
              <button class="settings-switch" role="switch" aria-checked="${!!startup.on}" aria-labelledby="settings-start-label" aria-describedby="settings-start-description" id="settings-start-toggle"><span></span></button>
            </div>
            <p id="settings-start-result" class="error" role="alert">${esc(sentence(startup.error))}</p>
          </div>`
              : ''
          }
        </section>
        <section class="card pad settings-panel">
          ${heading(icon('Network', 19), 'API access', d.local ? pill('This computer only', 'ok') : pill('Network access', 'warn'))}
          <p class="muted">${d.local ? 'Only apps on this computer can reach the API.' : 'Other computers that can reach this address can use the API with a key.'}</p>
          <div class="settings-net">
            <div><span class="muted">Listen address</span><code>${esc(d.listen)}</code></div>
            <div><span class="muted">Config file</span><code>${esc(d.config_file)}</code></div>
          </div>
          <p class="muted settings-tls">For Docker or LAN access, set <code>listen</code>, <code>tls_cert</code> and <code>tls_key</code> in your config file, then restart SubsRelay.</p>
          <a href="https://docs.subsrelay.com/network" target="_blank" rel="noopener noreferrer" class="link settings-docs">Network guide ${icon('ArrowUpRight', 16)}</a>
        </section>
      </div>
      <div class="stack">
        <section class="card pad settings-panel">
          <div id="settings-password-region">${passwordState()}</div>
          <div class="settings-sub">
            <h3>One-time sign-in link</h3>
            <p class="muted">Run this command in a terminal on this computer to generate a link.</p>
            ${command('dashboard command', 'agid dashboard')}
          </div>
        </section>
        ${
          plan.available
            ? `<section class="card pad settings-panel">
          ${heading(icon('Trash2', 19), 'Uninstall SubsRelay')}
          <p class="muted">Apps that rely on this server will stop working. You can choose to keep your settings and keys.</p>
          ${
            plan.local
              ? '<button id="settings-uninstall" class="btn settings-danger">Review uninstall options</button>'
              : `<p class="muted settings-tls">Uninstall directly on this computer by running</p>${command('uninstall command', 'agid uninstall')}`
          }
        </section>`
            : plan.problem
              ? `<p class="error" role="alert">Couldn’t load uninstall options. ${esc(plan.problem)}</p>`
              : ''
        }
      </div>
    </div>`)
  )
    return

  const folder = $('settings-folder')                   
  const path = $('settings-path')                    
  const save = $('settings-save')                     
  const folderResult = $('settings-folder-result')
  function updateSave() {
    save.disabled = !path.value.trim() || path.value === d.workspace
    folderResult.textContent = ''
  }
  if (save) path.oninput = updateSave
  folder.onsubmit = async (event) => {
    event.preventDefault()
    if (!d.local || !save || save.disabled) return
    path.readOnly = save.disabled = true
    folderResult.textContent = ''
    try {
      const result = await post('settings/workspace', { workspace: path.value })
      d.workspace = path.value = result.workspace
      if (folder.isConnected) toast('Working folder saved for new runs.')
    } catch (e) {
      folderResult.textContent = e.message
      save.disabled = false
    } finally {
      path.readOnly = false
    }
  }

  const toggle = $('settings-start-toggle')                     
  if (toggle)
    toggle.onclick = async () => {
      toggle.disabled = true
      const hint = $('settings-start-result')
      const description = $('settings-start-description')
      hint.textContent = ''
      try {
        const result = await post('settings/start-at-login', {
          on: toggle.getAttribute('aria-checked') !== 'true',
        })
        toggle.setAttribute('aria-checked', String(!!result.on))
        description.innerHTML = startText(result.on)
        if (result.error) hint.textContent = sentence(result.error)
        else if (toggle.isConnected)
          toast(result.on ? 'Start at login enabled.' : 'SubsRelay will run until you restart or sign out.')
      } catch (e) {
        hint.textContent = e.message
      } finally {
        toggle.disabled = false
      }
    }
  document.querySelectorAll                   ('[data-settings-copy]').forEach((button) => {
    button.onclick = () => copy(button.dataset.settingsCopy)
  })

  const passwordRegion = $('settings-password-region')
  passwordRegion.onclick = (event) => {
    const action = (event.target               ).closest('button')
    if (!action) return
    const remove = action.id === 'settings-remove'
    const verb = remove ? 'Remove' : d.password_set ? 'Change' : 'Set'
    const dialog = modal(
      verb + ' dashboard password',
      `
      <form id="settings-credentials" class="settings-modal" autocomplete="${demo ? 'off' : 'on'}">
        ${demo ? '<p class="settings-warning">Use sample passwords only. This preview does not save passwords.</p>' : ''}
        <p class="muted">${remove ? 'You’ll need a one-time link from agid dashboard to sign in. ' : ''}Saving signs out all other dashboard sessions.</p>
        <input type="text" autocomplete="username" value="SubsRelay dashboard" hidden>
        ${d.password_set ? '<label class="field">Current password<input type="password" name="current" autocomplete="current-password" required></label>' : ''}
        ${
          remove
            ? ''
            : `<label class="field">New password<input type="password" name="password" autocomplete="new-password" required minlength="8" maxlength="72" aria-describedby="settings-length">
          <span id="settings-length" class="muted small">At least 8 characters, up to 72 UTF-8 bytes.</span></label>`
        }
        <p class="error" role="alert" id="settings-password-error"></p>
        <div class="modal-actions"><button type="button" class="btn" data-close>Cancel</button>
          <button type="submit" class="btn ${remove ? 'danger' : 'primary'}">${verb} password</button>
        </div>
      </form>`,
    )
    const form = dialog.querySelector                 ('form')
    form.querySelector                  ('input[type="password"]').focus()
    const submit = form.querySelector                   ('button[type="submit"]')
    const result = $('settings-password-error')
    form.onsubmit = async (event) => {
      event.preventDefault()
      if (submit.disabled) return
      const fields = new FormData(form)
      const password = String(fields.get('password') ?? '')
      if (!remove && new TextEncoder().encode(password).length > 72) {
        result.textContent = 'Use a shorter password. Some characters use more than one byte.'
        return
      }
      submit.disabled = true
      result.textContent = ''
      try {
        const updated = await post('settings/password', { current: fields.get('current') || '', password })
        form.reset()
        if (form.isConnected) closeModal()
        if (!passwordRegion.isConnected) return
        d.password_set = updated.password_set
        passwordRegion.innerHTML = passwordState()
        if (dialog.open === false) $('settings-password').focus()
        toast(
          d.password_set ? 'Dashboard password saved.' : 'Password removed. Use a one-time link to sign in.',
        )
      } catch (e) {
        result.textContent = e.message
        submit.disabled = false
      }
    }
  }
  if (plan.available && plan.local) $('settings-uninstall').onclick = () => settingsUninstall(plan)
}

function settingsUninstall(plan     ) {
  const dialog = modal(
    'Uninstall SubsRelay',
    `<div class="settings-modal">
    <p class="muted">Choose what to remove from this computer. Review the affected files before confirming.</p>
    <div id="settings-modes" role="radiogroup" aria-label="What to remove">
      <label><input type="radio" name="settings-mode" value="program"><span><strong>Program only</strong><span class="muted">Keep settings, keys, sign-ins and usage for a later install.</span></span></label>
      <label><input type="radio" name="settings-mode" value="everything"><span><strong>Everything</strong><span class="muted">Delete local data and unlink this computer from your account.</span></span></label>
    </div>
    <div id="settings-impact" aria-live="polite"></div>
    <div class="modal-actions"><button class="btn" data-close>Cancel</button><button class="btn" id="settings-review" disabled>Review removal ${icon('ArrowRight', 16)}</button></div>
  </div>`,
    'wide',
  )
  const review = $('settings-review')                     
  const impact = $('settings-impact')
  const items = (values           = []) => values.map((v) => `<li>${esc(v)}</li>`).join('')
  let selected        
  dialog.querySelectorAll                  ('[name="settings-mode"]').forEach((radio) => {
    radio.onchange = () => {
      selected = radio.value
      const summary = plan[selected]
      review.disabled = !summary
      if (summary)
        impact.innerHTML = `<div class="settings-impact">
        <div><h3>Removes</h3><ul>${items(summary.removes)}</ul></div>
        <div><h3>Keeps</h3><ul>${items(summary.keeps)}</ul></div>
      </div>`
    }
  })
  review.onclick = () => {
    if (!plan.local || !plan[selected]) return
    const all = selected === 'everything'
    const title = all ? 'Remove everything' : 'Remove program'
    modal(
      title + '?',
      `<div class="settings-modal">
      <p>${
        all
          ? 'This permanently deletes the program, local settings, API keys, usage and sign-ins. This action cannot be undone.'
          : 'The program will stop and be deleted. Settings, API keys, sign-ins and usage will stay on this computer.'
      }</p>
      <p class="settings-warning">${demo ? 'This preview only simulates the removal.' : 'Connected apps will stop working.'}</p>
      <div id="settings-progress" role="status"></div>
      <div class="modal-actions"><button class="btn" data-close autofocus>Cancel</button>
        <button class="btn danger" id="settings-confirm">${title}</button>
      </div>
    </div>`,
    )
    const confirm = $('settings-confirm')                     
    const progress = $('settings-progress')
    const steps = (rows        = []) =>
      `<ul class="settings-steps">${(rows ?? [])
        .map(
          (s) =>
            `<li class="${s.error ? 'error' : ''}">${s.error ? icon('CircleAlert', 16) : icon('Check', 16)}<span>${esc(s.what)}${s.error ? ' · ' + esc(s.error) : ''}</span></li>`,
        )
        .join('')}</ul>`
    dialog.querySelector                   ('.modal-actions [data-close]').focus()
    confirm.onclick = async () => {
      if (confirm.disabled) return
      confirm.disabled = true
      progress.textContent = 'Uninstalling SubsRelay…'
      try {
        const outcome = await post('uninstall', { mode: selected })
        if (demo) {
          if (confirm.isConnected)
            modal(
              'Uninstall preview',
              `${steps(outcome.steps)}<div class="modal-actions"><button class="btn" data-close>Done</button></div>`,
            )
          return
        }
        // The server now stops. Do not ask it for another page.
        closeModal()
        state.page = ''
        $('app').hidden = true
        document.title = 'SubsRelay is uninstalled'
        const gate = $('gate')
        gate.hidden = false
        gate.innerHTML = `<section class="card pad settings-gone" role="status">
          <img src="brand/mark.svg" alt="" width="36" height="36">
          <h1>SubsRelay is uninstalled</h1>
          ${steps([...(outcome.steps ?? []), { what: all ? `Removing ${outcome.data_dir} and ${outcome.program} as the server stops.` : `Removing ${outcome.program} as the server stops.` }])}
          <p>${all ? '' : `Settings, keys and usage remain in <code>${esc(outcome.data_dir)}</code>. `}You can reinstall from <a class="link" href="https://subsrelay.com/">subsrelay.com</a>.</p>
          <p class="muted">You can close this tab.</p>
        </section>`
      } catch (e) {
        if (!progress.isConnected) {
          if (e.message !== 'login required') toast(e.message, true)
          return
        }
        progress.innerHTML = `<p class="error">${esc(e.message)}</p>${steps(e.body?.steps)}`
        confirm.disabled = false
      }
    }
  }
}

;
// start.ts
// Keep each agent's last result across a refresh, including the link status poll.
const setupTests = new Map                                                               ()
let setupPoll        
let setupRevision = 0

async function loadStart(initial      ) {
  clearTimeout(setupPoll)
  const revision = ++setupRevision
  const data = initial ?? (await api('start'))
  if (state.page !== 'start' || revision !== setupRevision) return
  syncSetup(data)

  const agents = (data.agents ?? []).filter((a) => a.enabled)
  const ready = agents.some((a) => a.ready)
  const account = data.account
  const steps = [...(account ? [!!account.linked] : []), ready, data.keys > 0, !!data.used]
  const done = steps.filter(Boolean).length
  const next = steps.indexOf(false)
  const complete = next === -1
  let current = 0

  // This is an illustration of the route, independent of the connected providers.
  const wires = [
    'M35 25H84C119 25 105 59 140 59H170',
    'M35 75H170',
    'M35 125H84C119 125 105 91 140 91H170',
    'M222 59H252C287 59 273 25 308 25H357',
    'M222 75H357',
    'M222 91H252C287 91 273 125 308 125H357',
  ]
  function diagram() {
    return `<div class="setup-art" role="img" aria-label="Example route from AI providers through agid to connected apps">
      <svg viewBox="0 0 392 150" fill="none" aria-hidden="true">
        ${wires
          .map(
            (path, i) => `<path d="${path}" stroke="var(--line-input)" stroke-width="1.6"/>
          <path class="setup-pulse" style="animation-delay:-${[0.4, 1.6, 2.7, 2.3, 0.2, 1][i]}s" d="${path}" pathLength="100"/>`,
          )
          .join('')}
      </svg>
      ${['claude-code', 'codex', 'antigravity'].map((p, i) => `<span class="setup-node" style="top:${((i + 0.5) * 100) / 3}%">${brand(p, 21)}</span>`).join('')}
      <div class="setup-chip"><img src="brand/mark.svg" width="34" height="34" alt=""></div>
      ${[icon('Workflow', 20), icon('SquareTerminal', 20), icon('PanelsTopLeft', 20)].map((g, i) => `<span class="setup-node setup-output" style="top:${((i + 0.5) * 100) / 3}%">${g}</span>`).join('')}
    </div>`
  }
  function step(title        , body        , controls = '') {
    const i = current++
    return `<li class="setup-step ${steps[i] ? 'is-done' : i === next ? 'is-next' : ''}">
      <span class="setup-check" aria-label="${steps[i] ? 'Complete' : 'Incomplete'}">${steps[i] ? icon('Check', 15) : i + 1}</span>
      <div class="setup-copy"><div class="setup-summary"><div><h3>${title}</h3>${body}</div>${controls}</div></div>
    </li>`
  }
  const guides = [
    ['n8n', 'n8n', icon('Workflow', 18)],
    ['OpenAI Python', 'openai-python', icon('SquareTerminal', 18)],
    ['OpenAI Node.js', 'openai-node', icon('CodeXml', 18)],
    ['LangChain', 'langchain-python', icon('Network', 18)],
    ['Open WebUI', 'open-webui', icon('PanelsTopLeft', 18)],
    ['Continue', 'continue', icon('Bot', 18)],
  ]
  function portalLink(url        ) {
    // The address is supplied by the machine service. Never navigate a script URL.
    try {
      const target = new URL(url)
      if (
        target.protocol === 'https:' ||
        (target.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(target.hostname))
      ) {
        return `<a class="btn primary" target="_blank" rel="noopener noreferrer" href="${esc(target.href)}">Open portal ${icon('ArrowUpRight', 16)}</a>`
      }
    } catch {}
    return '<span class="error">Invalid approval link. Try linking again.</span>'
  }
  function accountStep() {
    if (!account) return ''
    const link = data.link || {}
    if (account.linked) {
      return step(
        'Link this computer',
        `<p class="muted">Connected to <strong>${esc(account.account || 'your account')}</strong>${planNames[account.plan] ? ' · ' + esc(planNames[account.plan]) : ''}</p>
        ${account.problem ? `<p class="error">${esc(account.problem)}</p>` : ''}`,
      )
    }
    if (link.running) {
      const expires = link.expires
        ? new Date(link.expires * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
        : ''
      return step(
        'Link this computer',
        link.code
          ? `
        <p class="muted">Sign in to the portal and approve only if the codes match.</p>
        <div class="row wrap setup-link"><code>${esc(link.code)}</code>${portalLink(link.url)}</div>
        <p class="small muted" role="status">Waiting for approval${expires ? ' until ' + esc(expires) : ''}…</p>`
          : '<p class="muted" role="status">Requesting an approval code…</p>',
      )
    }
    return step(
      'Link this computer',
      `<p class="muted">An account is required for API requests, even on Free.</p><p class="error" id="setup-link-error" role="alert">${esc(sentence(link.error))}</p>`,
      '<button class="btn primary" id="setup-link">Link computer</button>',
    )
  }
  function agentStep() {
    const i = current++
    const rows = agents
      .map((a) => {
        const result = setupTests.get(a.name)
        return `<div class="setup-agent" data-agent="${esc(a.name)}">
        <div class="setup-agent-row">
          <div class="setup-agent-name"><span class="row strong">${brand(a.name, 19)}${esc(label(a.name))}</span>
            ${a.detail ? `<p class="small muted setup-detail">${esc(a.detail)}</p>` : ''}
          </div>
          ${pill(a.ready ? 'Ready' : 'Not ready', a.ready ? 'ok' : 'warn')}
          ${a.testable ? `<button class="btn sm" data-setup-test aria-label="Send a test prompt to ${esc(label(a.name))}" ${result?.running ? 'disabled' : ''}>${icon('Play', 13)} Test prompt</button>` : ''}
        </div>
        <p class="small setup-test-result ${result?.failed ? 'error' : result?.running ? 'muted' : 'success'}" role="status">${esc(result?.text || '')}</p>
      </div>`
      })
      .join('')
    return `<li class="setup-step ${ready ? 'is-done' : i === next ? 'is-next' : ''}">
      <span class="setup-check" aria-label="${ready ? 'Complete' : 'Incomplete'}">${ready ? icon('Check', 15) : i + 1}</span>
      <div class="setup-copy">
        <div class="between wrap"><h3>Set up an agent</h3><a href="#providers" class="link">Providers ${icon('ArrowRight', 15)}</a></div>
        ${rows ? `<div class="setup-agents">${rows}</div>` : '<p class="muted">No agents configured yet.</p>'}
        <p class="muted setup-add">Run <button class="setup-command" id="setup-command" aria-label="Copy agid setup"><code>agid setup</code>${icon('Copy', 13)}</button> on this computer to add or change agents.</p>
      </div>
    </li>`
  }
  if (
    !mount(`<div class="stack setup-root">
    <section class="card setup-intro">
      <div>
        <h2>${account?.problem ? 'Check your account' : complete ? 'Your API is ready' : 'Set up your local API'}</h2>
        <p class="muted">${done} of ${steps.length} steps complete${complete ? '' : ' · Start with any step'}</p>
        <div class="setup-progress" role="progressbar" aria-label="Setup progress" aria-valuenow="${done}" aria-valuemin="0" aria-valuemax="${steps.length}">
          ${steps.map((_, i) => `<span class="${i < done ? 'filled' : ''}"></span>`).join('')}
        </div>
      </div>${diagram()}
    </section>
    <div class="setup-grid">
      <ol class="card setup-list" aria-label="Setup checklist">
        ${accountStep()}
        ${agentStep()}
        ${step(
          'Create an API key',
          `<p class="muted">${data.keys ? `${num(data.keys)} active key${data.keys === 1 ? '' : 's'}. ` : ''}Use a separate key for each app.</p>`,
          `<button class="btn ${data.keys ? '' : 'primary'}" id="setup-key">${icon('Plus', 16)} Create key</button>`,
        )}
        ${step(
          'Send your first request',
          `<p class="muted">${data.used ? 'An app has made a request with your key.' : data.keys ? 'Connect an app, send a request and refresh to check it.' : 'Create a key first, then follow an integration guide.'}</p>`,
          data.used ? `<a href="#logs" class="link">View logs ${icon('ArrowRight', 15)}</a>` : '',
        )}
      </ol>
      <aside class="card setup-guide">
        <h2>Connect an app</h2>
        <p class="muted">Enter the base URL and your API key in an OpenAI-compatible app, then choose a model.</p>
        <div class="setup-code"><code>${esc(data.base_url)}</code><button class="btn ghost square" id="setup-url" title="Copy base URL" aria-label="Copy base URL">${icon('Copy', 16)}</button></div>
        <h3>Integration guides</h3>
        <div class="setup-guides">
          ${guides
            .map(
              ([
                name,
                path,
                glyph,
              ]) => `<a target="_blank" rel="noopener noreferrer" href="https://docs.subsrelay.com/integrations/${path}">
            <span>${glyph}</span>${name}${icon('ArrowUpRight', 16)}</a>`,
            )
            .join('')}
        </div>
        <a class="link" target="_blank" rel="noopener noreferrer" href="https://docs.subsrelay.com/integrations">All guides ${icon('ArrowUpRight', 16)}</a>
      </aside>
    </div>
  </div>`)
  )
    return

  const element = document.querySelector('.setup-root')
  const here = () => state.page === 'start' && revision === setupRevision && element?.isConnected
  $('setup-url').onclick = () => copy(data.base_url)
  $('setup-command').onclick = () => copy('agid setup')
  $('setup-key').onclick = () => createKey()
  const startLink = $('setup-link')                     
  if (startLink)
    startLink.onclick = async () => {
      startLink.disabled = true
      startLink.textContent = 'Requesting code…'
      $('setup-link-error').textContent = ''
      try {
        const nextLink = await post('link')
        if (!here()) return
        if (nextLink.running) await loadStart({ ...data, link: nextLink })
        else refresh()
      } catch (e) {
        if (!here()) return
        $('setup-link-error').textContent = e.message
        startLink.disabled = false
        startLink.textContent = 'Link computer'
      }
    }

  // Poll only the lightweight link endpoint while portal approval is pending.
  async function pollLink() {
    if (!here()) return
    const result = await api('link').catch(() => null)
    if (!here()) return
    if (result && (!result.link?.running || result.account?.linked || result.link?.code !== data.link.code)) {
      await loadStart({ ...data, link: result.link, account: result.account })
    } else setupPoll = window.setTimeout(pollLink, 3000)
  }
  if (account && !account.linked && data.link?.running) setupPoll = window.setTimeout(pollLink, 3000)

  document.querySelectorAll                   ('[data-setup-test]').forEach((button) => {
    button.onclick = async () => {
      const name = button.closest             ('[data-agent]').dataset.agent
      function show(text        , failed = false, running = false) {
        setupTests.set(name, { text, running, failed })
        const row = document.querySelector(`.setup-agent[data-agent="${CSS.escape(name)}"]`)
        if (!row) return
        const control = row.querySelector                   ('button')
        if (control) control.disabled = running
        const output = row.querySelector             ('.setup-test-result')
        output.className = `small setup-test-result ${failed ? 'error' : running ? 'muted' : 'success'}`
        output.textContent = text
      }
      show('Waiting for a reply…', false, true)
      try {
        const r = await post(`providers/${encodeURIComponent(name)}/test`)
        if (r.ok) show(`Replied “${r.reply}” in ${Number(r.seconds).toFixed(1)} s.`)
        else show(sentence(r.error) || 'No reply received.', true)
      } catch (e) {
        show(e.message, true)
      }
    }
  })
}

;
// update.ts
async function loadVersion() {
  const info = (versionInfo = await api('version'))
  renderService(true)
  const bar = $('update')
  let later = ''
  try {
    later = localStorage.getItem('subsrelay-update-later') || ''
  } catch {}
  if (!info.update || later === info.update) return
  bar.hidden = false
  bar.innerHTML = `<div class="between wrap"><div><strong>SubsRelay ${esc(info.update)} is available</strong>
  <p id="update-text" aria-live="polite">${info.can_update ? 'The update restarts agid and keeps your keys and settings.' : 'Run this command on this machine to install the new version.'}</p></div>
  <div class="row wrap"><button class="btn sm" id="copy-update"><code>${esc(info.command)}</code>${icon('Copy', 14)}</button>
  <button class="btn sm" id="later">Not now</button>${info.can_update ? '<button class="btn primary sm" id="update-now">Update now</button>' : ''}</div></div>`
  $('copy-update').onclick = () => copy(info.command)
  $('later').onclick = () => {
    try {
      localStorage.setItem('subsrelay-update-later', info.update)
    } catch {}
    bar.hidden = true
  }
  if (!info.can_update) return
  $('update-now').onclick = async () => {
    const say = (v        ) => ($('update-text').textContent = v)
    const busy = (on         ) => bar.querySelectorAll('button').forEach((b) => (b.disabled = on))
    busy(true)
    say('Downloading and verifying the update…')
    try {
      const r = await post('update')
      if (!r.restarting) {
        say('Installed ' + r.version + '. Restart SubsRelay where it runs with agid serve.')
        $('update-now').hidden = true
        return
      }
      say('Waiting for agid to restart…')
      const until = Date.now() + 90000
      while (Date.now() < until) {
        await new Promise((resolve) => setTimeout(resolve, 1000))
        try {
          if ((await api('version', { signal: AbortSignal.timeout(3500) })).version === r.version)
            return location.reload()
        } catch (err) {
          if (err.message === 'login required') return
        }
      }
      say('The server has not returned yet. Run agid service status to check it.')
    } catch (err) {
      say(err.message)
    } finally {
      busy(false)
    }
  }
}

;
// usage.ts
                 
             
               
                   
                  
                
                      
                       
                  
                        
                   
 
                                                            
let usageBy                  = 'key'
let usageSort            = 'requests'
let usageAsc = false
let usageMetric                                     = 'requests'
let usageGeneration = 0

async function loadUsage() {
  const generation = ++usageGeneration
  const days = state.days
  const [keys, models] = await Promise.all([
    api('usage?by=key&days=' + days),
    api('usage?by=model&days=' + days),
  ])
  if (generation !== usageGeneration || state.page !== 'usage' || state.days !== days) return
  const data                                         = { key: keys.rows, model: models.rows }
  const total = (name                                  ) => data.key.reduce((n, row) => n + row[name], 0)
  const input = total('input_tokens')
  const output = total('output_tokens')
  const tokens = input + output
  const percent = (n        ) => (tokens ? (100 * n) / tokens : 0)
  const legend = (name        , value        , kind        ) =>
    `<div class="between usage-legend">
       <span class="row"><i class="${kind}"></i>${name}</span>
       <span class="mono">${num(value)}<span class="muted">${percent(value).toFixed(1)}%</span></span>
     </div>`
  if (
    !mount(`<div class="usage-root stack">
      <div class="usage-charts">
        <section class="usage-split card">
          <h2>Token usage</h2>
          <div class="usage-token-count mono">${num(tokens)}</div>
          <div class="usage-share" aria-hidden="true">
            <div class="usage-in" style="flex-grow:${percent(input)}"></div>
            <div class="usage-out" style="flex-grow:${percent(output)}"></div>
          </div>
          ${legend('Input', input, 'usage-in')}${legend('Output', output, 'usage-out')}
        </section>
        <section class="card usage-top">
          <div class="between">
            <h2>Top models</h2>
            <select id="usage-metric" aria-label="Rank models by">
              <option value="requests">Requests</option>
              <option value="tokens">Tokens</option>
              <option value="cost_usd">Est. cost</option>
            </select>
          </div>
          <div id="usage-ranks"></div>
        </section>
      </div>
      <section class="card usage-details">
        <div class="usage-controls">
          <div class="tabs" role="group" aria-label="Group usage">
            <button id="usage-key">By API key</button>
            <button id="usage-model">By model</button>
          </div>
          <label class="usage-search">${icon('Search', 16)}<input type="search" id="usage-query" autocomplete="off"></label>
          <button id="usage-export" class="btn" title="Export filtered rows to CSV" aria-label="Export filtered rows to CSV">${icon('FileDown', 16)}<span>Export CSV</span></button>
        </div>
        <div class="usage-sort-mobile">
          <label for="usage-order">Sort by</label>
          <select id="usage-order"></select>
          <button id="usage-direction" class="btn square"></button>
        </div>
        <div id="usage-table"></div>
        <footer class="usage-foot muted small">${icon('Info', 15)}<span>Estimates use API rates for comparison. Your subscription is billed separately.</span></footer>
      </section>
    </div>`)
  )
    return
  const metric = $('usage-metric')                     
  const query = $('usage-query')                    
  const exportButton = $('usage-export')                     
  const table = $('usage-table')
  const order = $('usage-order')                     
  const direction = $('usage-direction')
  const groups = ['key', 'model']         
  metric.value = usageMetric
  function modelChart() {
    const value = (row          ) =>
      usageMetric === 'tokens' ? row.input_tokens + row.output_tokens : row[usageMetric]
    const top = [...data.model].sort((a, b) => value(b) - value(a)).slice(0, 4)
    const max = top.length ? value(top[0]) : 0
    const target = $('usage-ranks')
    target.innerHTML = top.length
      ? top
          .map((r) => {
            const n = value(r)
            const display = usageMetric === 'cost_usd' ? usd(n) : num(n)
            const provider = r.provider || 'unknown'
            const model = esc(r.label || r.key || 'Unknown model')
            return `<button class="usage-rank" title="View logs for ${model}" aria-label="View logs for ${model}, ${display} ${esc(metric.selectedOptions[0].text)}">
        <span class="row">${brand(provider, 20)}<span>${model}</span></span>
        <span class="usage-bar"><span style="background:${color(provider)};width:${max ? (100 * n) / max : 0}%"></span></span>
        <span class="mono">${display}</span>
      </button>`
          })
          .join('')
      : '<p class="muted">No model activity in this period.</p>'
    target.querySelectorAll('button').forEach((button, index) => {
      button.onclick = () => openLogs({ model: top[index].key })
    })
  }
  metric.onchange = () => {
    usageMetric = metric.value                      
    modelChart()
  }
  const columns = ()                        => [
    ['label', usageBy === 'key' ? 'API key' : 'Model'],
    ['requests', 'Requests'],
    ['errors', 'Errors'],
    ['input_tokens', 'Input tokens'],
    ['output_tokens', 'Output tokens'],
    ['cost_usd', 'Est. cost'],
    ['avg_latency_ms', 'Avg. latency'],
    ['last_used', 'Last used'],
  ]
  function sortBy(column           ) {
    usageAsc = usageSort === column ? !usageAsc : column === 'label'
    usageSort = column
    draw()
  }
  function sortRows() {
    const text = query.value.trim().toLowerCase()
    return data[usageBy]
      .filter((r) => [r.label, r.key, r.provider && label(r.provider)].join(' ').toLowerCase().includes(text))
      .sort((a, b) => {
        const delta = usageSort === 'label' ? a.label.localeCompare(b.label) : a[usageSort] - b[usageSort]
        return (usageAsc ? delta : -delta) || a.key.localeCompare(b.key)
      })
  }
  function usageRow(r          ) {
    const name = esc(r.label || r.key || 'Unknown')
    const mark =
      usageBy === 'model'
        ? brand(r.provider || '', 22)
        : `<span class="usage-key-icon">${icon('KeyRound', 15)}</span>`
    const sub = usageBy === 'model' ? esc(label(r.provider || '')) : esc(r.key)
    return `<tr>
      <td><div class="row">${mark}<div class="usage-name">
        <strong title="${name}">${name}</strong><span class="small muted${usageBy === 'key' ? ' mono' : ''}" title="${sub}">${sub}</span>
      </div></div></td>
      <td class="num" data-title="Requests">${num(r.requests)}</td>
      <td class="num ${r.errors ? 'error' : 'muted'}" data-title="Errors">${num(r.errors)}</td>
      <td class="num" data-title="Input tokens">${num(r.input_tokens)}</td>
      <td class="num" data-title="Output tokens">${num(r.output_tokens)}</td>
      <td class="num" data-title="Est. cost">${usd(r.cost_usd)}</td>
      <td class="num" data-title="Avg. latency">${ms(r.avg_latency_ms)}</td>
      <td class="usage-last muted" data-title="Last used" title="${esc(when(r.last_used / 1000))}">${esc(ago(r.last_used / 1000))}</td>
      <td><button class="usage-open" title="View logs for ${name}" aria-label="View logs for ${name}">${icon('ArrowUpRight', 16)}</button></td>
    </tr>`
  }
  function draw() {
    const rows = sortRows()
    exportButton.disabled = !rows.length
    order.value = usageSort
    direction.setAttribute('aria-label', usageAsc ? 'Sort descending' : 'Sort ascending')
    direction.innerHTML = usageAsc ? icon('ArrowUp') : icon('ArrowDown')
    if (!rows.length) {
      table.innerHTML = data[usageBy].length
        ? empty('Search', 'No matches', 'Try another name or clear the search.')
        : empty(
            'ChartColumnBig',
            'No usage in this period',
            'Choose a longer date range or send your first request.',
          )
      return
    }
    const header = columns()
      .map(([column, name]) => {
        const sorted = column === usageSort
        const order = usageAsc ? 'ascending' : 'descending'
        const indicator = sorted
          ? usageAsc
            ? icon('ArrowUp', 13)
            : icon('ArrowDown', 13)
          : icon('ArrowUpDown', 12)
        return `<th${sorted ? ` aria-sort="${order}"` : ''}>
        <button data-sort="${column}" title="Sort by ${name}">${name}${indicator}</button></th>`
      })
      .join('')
    table.innerHTML = `<table aria-label="Usage by ${usageBy}"><thead><tr>${header}<th aria-label="View logs"></th></tr></thead>
      <tbody>${rows.map(usageRow).join('')}</tbody></table>`
    table.querySelectorAll                   ('[data-sort]').forEach((button) => {
      button.onclick = () => {
        sortBy(button.dataset.sort             )
        table.querySelector                   ('[aria-sort] button')?.focus({ preventScroll: true })
      }
    })
    table.querySelectorAll                     ('tbody tr').forEach((tr, i) => {
      tr.onclick = () => openLogs({ [usageBy]: rows[i].key })
    })
  }
  function group() {
    for (const id of groups) {
      const btn = $('usage-' + id)
      btn.classList.toggle('active', usageBy === id)
      btn.setAttribute('aria-pressed', String(usageBy === id))
    }
    query.value = ''
    query.placeholder = usageBy === 'key' ? 'Search API keys' : 'Search models'
    query.setAttribute('aria-label', query.placeholder)
    order.innerHTML = columns()
      .map(([id, name]) => `<option value="${id}">${name}</option>`)
      .join('')
    draw()
  }
  for (const id of groups)
    $('usage-' + id).onclick = () => {
      usageBy = id
      group()
    }
  order.onchange = () => sortBy(order.value             )
  direction.onclick = () => sortBy(usageSort)
  query.oninput = draw
  exportButton.onclick = () => {
    // Escape CSV quotes and keep untrusted labels from becoming spreadsheet formulas.
    const csvCell = (v                 ) => {
      const text = typeof v === 'string' && /^[\s\u0000-\u001f]*[=+@-]/.test(v) ? "'" + v : String(v)
      return '"' + text.replace(/"/g, '""') + '"'
    }
    const lines = [
      [
        'Name',
        usageBy === 'key' ? 'Key ID' : 'Provider',
        'Requests',
        'Errors',
        'Input tokens',
        'Output tokens',
        'Est. cost (USD)',
        'Avg. latency (ms)',
        'Last used (UTC)',
      ],
      ...sortRows().map((r) => [
        r.label,
        usageBy === 'key' ? r.key : r.provider || '',
        r.requests,
        r.errors,
        r.input_tokens,
        r.output_tokens,
        r.cost_usd,
        r.avg_latency_ms,
        r.last_used ? new Date(r.last_used).toISOString() : '',
      ]),
    ]
    const csv = lines.map((row) => row.map(csvCell).join(',')).join('\r\n')
    const file = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
    const link = document.createElement('a')
    link.href = file
    link.download = `subsrelay-usage-${usageBy}-${days}d.csv`
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(file), 30000)
  }
  modelChart()
  group()
}

;
// shell.ts
let versionInfo      = {}
let apiBase = ''
let linkedAccount     
let pageLoad = 0
const planNames = {
  cloud: 'Cloud',
  free: 'Free',
  business: 'Business',
  local: 'Unlimited Local',
  unlimited: 'Unlimited Local',
}
const menus = [
  ['Workspace', 'overview', 'usage', 'logs'],
  ['Configuration', 'providers', 'keys', 'settings'],
]
const themeButton = $('theme')
function themeLabel() {
  const dark = document.documentElement.dataset.theme === 'dark'
  themeButton.innerHTML = icon(dark ? 'Sun' : 'Moon', 19)
  themeButton.title = 'Switch to ' + (dark ? 'light' : 'dark') + ' theme'
  themeButton.setAttribute('aria-label', themeButton.title)
}
function toggleTheme() {
  const mode = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark'
  window.subsrelayTheme.pick(mode)
  if (demo && location.protocol === 'file:') document.documentElement.dataset.theme = mode
  themeLabel()
}
new MutationObserver(themeLabel).observe(document.documentElement, {
  attributes: true,
  attributeFilter: ['data-theme'],
})
themeLabel()
themeButton.onclick = toggleTheme
const navItem = (key        ) =>
  `<a class="navlink" data-page="${key}" href="#${key}">${icon(navIcons[key], 18)}${titles[key]}${key === 'start' ? '<span id="setup-check"></span>' : ''}</a>`
$('navigation').innerHTML =
  menus
    .map(
      ([heading, ...pages]) =>
        `<div class="navgroup"><div class="navtitle">${heading}</div>${pages.map(navItem).join('')}</div>`,
    )
    .join('') +
  `<div class="navgroup resources"><div class="navtitle">Resources</div>${navItem('start')}</div>`
$('docs').innerHTML = icon('BookOpen', 18) + 'Documentation' + icon('ArrowUpRight', 15)
$('navigation').lastElementChild .append($('docs'))
$('commands').innerHTML =
  icon('Search', 18) +
  '<span>Quick actions</span><kbd>' +
  (navigator.platform.includes('Mac') ? '⌘' : 'Ctrl') +
  ' K</kbd>'
$('show-nav').innerHTML = icon('Menu', 21)
$('hide-nav').innerHTML = icon('X', 20)
$('refresh').innerHTML = icon('RefreshCw', 16)
$('preview-tag').hidden = !demo
$('preview-tag').onclick = () =>
  modal(
    'Simulated data',
    '<p>This preview uses fictional accounts and requests. Changes stay in this tab and reset when you reload. It cannot contact agid or change your computer.</p><div class="modal-actions"><button class="btn primary" data-close>Got it</button></div>',
  )
function showNav(open         ) {
  $('app').classList.toggle('menu-open', open)
  $('veil').hidden = !open
  $('show-nav').setAttribute('aria-expanded', String(open))
  document.querySelector             ('.workspace') .inert = open
  $('sidebar').inert = !open && matchMedia('(max-width: 900px)').matches
  if (open) $('hide-nav').focus()
}
$('show-nav').onclick = () => showNav(true)
$('hide-nav').onclick = $('veil').onclick = () => {
  showNav(false)
  $('show-nav').focus()
}
matchMedia('(max-width: 900px)').onchange = () => showNav(false)
$('navigation').onclick = () => showNav(false)
document.querySelector('.skip') .addEventListener('click', (e) => {
  e.preventDefault()
  $('page-title').focus()
})
function updateAccount(a     ) {
  linkedAccount = a
  const name = a?.linked ? a.account || 'Linked account' : 'Local dashboard'
  const plan = a?.linked ? (planNames[a.plan] || a.plan || 'Linked') + ' plan' : 'This machine'
  $('identity').innerHTML =
    `<span class="avatar">${a?.linked ? esc(name.slice(0, 2).toUpperCase()) : icon('UserRound', 17)}</span><span><strong>${esc(name)}</strong><small>${esc(plan)}</small></span>${icon('ChevronsUpDown', 16)}`
}
function renderService(reachable         ) {
  $('service').innerHTML =
    `<span class="row">${icon('Server', 17)}Local server</span><span class="service-state ${reachable ? '' : 'offline'}"><i></i>${reachable ? 'Running' : 'Unavailable'}</span>${versionInfo.version ? `<span class="version">agid ${esc(versionInfo.version)}</span>` : ''}`
}
function renderEndpoint(base        ) {
  apiBase = base
  $('endpoint').innerHTML =
    `<span class="row local-label">${icon('Monitor', 17)}Local API</span>${base ? `<button id="copy-endpoint" aria-label="Copy API base URL" title="Copy ${esc(base)}"><span class="copy-label">API URL</span><code>${esc(base)}</code>${icon('Copy', 15)}</button>` : ''}`
  if (base) $('copy-endpoint').onclick = () => copy(base)
}
function syncSetup(data     ) {
  if (!data) return
  renderEndpoint(data.base_url)
  if (data.account) updateAccount(data.account)
  const checks = [data.keys > 0, data.agents?.some((a) => a.enabled && a.ready), data.used]
  if (data.account) checks.push(data.account.linked)
  $('setup-check').innerHTML = checks.every(Boolean)
    ? icon('CircleCheck', 16)
    : checks.filter(Boolean).length + '/' + checks.length
}
$('service').onclick = () => {
  showNav(false)
  modal(
    'Local server',
    `<div class="stack"><p>${esc($('service').querySelector('.service-state')?.textContent)} · agid ${esc(versionInfo.version || '')}</p>
    ${apiBase ? `<div class="field">API base URL<button class="btn" id="copy-service"><code>${esc(apiBase)}</code>${icon('Copy', 15)}</button></div>` : ''}
    <p class="muted">Manage the workspace, network access and startup options on this machine in Settings.</p>
    <button class="btn primary" id="service-settings">Open settings${icon('ArrowRight')}</button></div>`,
  )
  if (apiBase) $('copy-service').onclick = () => copy(apiBase)
  $('service-settings').onclick = () => go('settings')
}
$('identity').onclick = () => {
  showNav(false)
  modal(
    'Account',
    `<div class="stack">
    <p>${linkedAccount?.linked ? 'Signed in as <strong>' + esc(linkedAccount.account || 'SubsRelay user') + '</strong> · ' + esc(planNames[linkedAccount.plan] || linkedAccount.plan || 'Linked') : 'This dashboard runs on your computer.'}</p>
    <a href="https://portal.subsrelay.com/" target="_blank" rel="noopener noreferrer" class="btn">Account portal ${icon('ArrowUpRight')}</a>
    <button class="btn" id="logout">${icon('LogOut')}Sign out of dashboard</button></div>`,
  )
  $('logout').onclick = async () => {
    const btn = $('logout')                     
    btn.disabled = true
    try {
      await post('logout')
      if (demo) showLogin(true)
      else location.reload()
    } catch (e) {
      btn.disabled = false
      if (e.message !== 'login required') toast(e.message, true)
    }
  }
}
function showLogin(passwordSet         ) {
  session++
  pageLoad++
  state.page = ''
  clearTimeout(logTimer)
  clearTimeout(setupPoll)
  setupTests.clear()
  closeModal()
  $('app').hidden = true
  $('update').hidden = true
  $('setup-check').replaceChildren()
  logFilters = {}
  logOffset = 0
  graphProvider = ''
  $('gate').hidden = false
  $('content').replaceChildren()
  $('actions').replaceChildren()
  $('gate').innerHTML = `<div class="signin">
    <div class="wordmark"><img alt="" src="brand/mark.svg" width="34" height="34">SubsRelay</div>
    <form id="signin" class="card stack">
      <h1>Local dashboard</h1>
      ${demo ? '<p class="muted">Simulated data. Resume the preview without a password.</p>' : passwordSet === false ? '' : `<label class="field">Dashboard password<input id="password" required type="password" autocomplete="current-password"></label>`}
      ${passwordSet === false && !demo ? '' : `<button type="submit" class="btn primary">${demo ? 'Resume preview' : 'Sign in'}</button>`}
      <p role="alert" id="signin-error" class="error"></p>
      <p class="muted">For a one-time sign-in link, run this command on the computer running SubsRelay.</p>
      <button type="button" class="btn" id="copy-login"><code>agid dashboard</code>${icon('Copy', 16)}</button>
    </form></div>`
  $('copy-login').onclick = () => copy('agid dashboard')
  $('password')?.focus()
  $('signin').onsubmit = async (e) => {
    e.preventDefault()
    const button = $('signin').querySelector                   ('button[type=submit]') 
    button.disabled = true
    try {
      await post('login', { password: ($('password')                    )?.value || '' })
      $('gate').replaceChildren()
      await boot()
    } catch (err) {
      button.disabled = false
      $('signin-error').textContent =
        err.status === 429
          ? 'Too many attempts. Try again in 15 minutes or use a one-time link.'
          : err.status === 401
            ? 'Incorrect password. Try again.'
            : 'Unable to sign in. Check that agid is running.'
    }
  }
}
function quickActions() {
  const actions = Object.keys(titles).map((page) => ({
    title: titles[page],
    glyph: navIcons[page],
    run: () => go(page),
  }))
  actions.push(
    { title: 'Create API key', glyph: 'Plus', run: () => createKey() },
    { title: 'Show failed requests', glyph: 'CircleAlert', run: () => openLogs({ errors: true }) },
    { title: 'Switch theme', glyph: 'SunMoon', run: toggleTheme },
  )
  if (apiBase) actions.push({ title: 'Copy API base URL', glyph: 'Copy', run: () => copy(apiBase) })
  modal(
    'Quick actions',
    '<div class="field"><input id="command" type="search" placeholder="Find a page or action…" aria-label="Find a page or action" autocomplete="off"><div id="commands-list"></div></div>',
  )
  const search = $('command')                    
  let current = 0
  function show() {
    const items = actions.filter((a) => a.title.toLowerCase().includes(search.value.trim().toLowerCase()))
    $('commands-list').innerHTML =
      items.map((a) => `<button class="navlink">${icon(a.glyph)}${esc(a.title)}</button>`).join('') ||
      '<p class="muted">No matching actions</p>'
    const buttons = $('commands-list').querySelectorAll('button')
    buttons.forEach(
      (btn, i) =>
        (btn.onclick = () => {
          closeModal()
          items[i].run()
        }),
    )
    current = 0
    buttons[0]?.classList.add('chosen')
    search.onkeydown = (e) => {
      if (!buttons.length) return
      if (e.key === 'Enter') buttons[current].click()
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        buttons[current].classList.remove('chosen')
        current = (current + (e.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length
        buttons[current].classList.add('chosen')
        buttons[current].scrollIntoView({ block: 'nearest' })
      }
    }
  }
  search.oninput = show
  show()
  search.focus()
}
$('commands').onclick = quickActions
document.addEventListener('keydown', (e) => {
  if (!state.page || sheet.open) return
  if (e.key === 'Escape' && !$('veil').hidden) {
    showNav(false)
    $('show-nav').focus()
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    showNav(false)
    quickActions()
  }
})
function currentHash() {
  const raw = location.hash.slice(1)
  return Object.hasOwn(titles, raw) ? raw : ''
}
function go(page        ) {
  closeModal()
  if (!Object.hasOwn(titles, page)) page = 'overview'
  if (currentHash() === page) navigate(page)
  else location.hash = page
}
function navigate(page        , initial      ) {
  closeModal()
  showNav(false)
  state.page = page
  window.scrollTo(0, 0)
  $('page-title').textContent = titles[page]
  document.title = titles[page] + ' · SubsRelay'
  document.querySelectorAll             ('[data-page]').forEach((el) => {
    if (el.dataset.page === page) el.setAttribute('aria-current', 'page')
    else el.removeAttribute('aria-current')
  })
  $('range').hidden = !['overview', 'usage'].includes(page)
  $('content').innerHTML =
    '<div class="pending"><span></span>Loading ' + esc(titles[page].toLowerCase()) + '…</div>'
  $('actions').replaceChildren()
  refresh(initial)
}
window.addEventListener('hashchange', () => {
  if (!$('app').hidden) navigate(currentHash() || 'overview')
})
$('refresh').onclick = () => refresh()
async function refresh(initial      ) {
  const epoch = ++pageLoad
  const page = state.page
  if (!page) return
  const button = $('refresh')                     
  button.disabled = true
  $('content').setAttribute('aria-busy', 'true')
  $('range').innerHTML = [1, 7, 30, 90]
    .map(
      (d) =>
        `<button data-days="${d}" class="${d === state.days ? 'active' : ''}" aria-pressed="${d === state.days}">${d === 1 ? 'Today' : d + ' days'}</button>`,
    )
    .join('')
  $('range')
    .querySelectorAll('button')
    .forEach(
      (b) =>
        (b.onclick = () => {
          state.days = Number(b.dataset.days)
          refresh()
        }),
    )
  try {
    await {
      overview: loadOverview,
      usage: loadUsage,
      logs: loadLogs,
      keys: loadKeys,
      providers: loadProviders,
      settings: loadSettings,
      start: () => loadStart(initial),
    }[page]()
    if (epoch === pageLoad) renderService(true)
  } catch (e) {
    if (epoch !== pageLoad || e.message === 'login required') return
    renderService(false)
    mount(
      `<div class="card pad">${empty('Unplug', 'Could not load ' + titles[page].toLowerCase(), e.message === 'Failed to fetch' ? 'Check that agid is running on this machine.' : e.message)}<button id="retry" class="btn">${icon('RefreshCw')}Try again</button></div>`,
    )
    $('retry').onclick = () => refresh()
  } finally {
    if (epoch === pageLoad) {
      button.disabled = false
      $('content').removeAttribute('aria-busy')
    }
  }
}
async function boot() {
  $('gate').hidden = true
  $('app').hidden = false
  showNav(false)
  updateAccount(null)
  renderEndpoint('')
  renderService(true)
  loadVersion().catch(() => {})
  if (currentHash() && currentHash() !== 'start') navigate(currentHash())
  else $('content').innerHTML = '<div class="pending"><span></span>Checking local server…</div>'
  let data     
  try {
    data = await api('start')
    syncSetup(data)
  } catch {}
  if (!state.page && !$('app').hidden)
    navigate(
      currentHash() ||
        (data && ((data.account && !data.account.linked) || !data.keys || !data.agents.some((a) => a.ready))
          ? 'start'
          : 'overview'),
      data,
    )
}
boot()

})();
