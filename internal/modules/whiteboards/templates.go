package whiteboards

type templateNode struct {
	TempID int64
	Kind   string
	Shape  string
	X      float64
	Y      float64
	W      float64
	H      float64
	Color  string
	Title  string
	Body   string
	Z      int
}

type templateEdge struct {
	From       int64
	To         int64
	Label      string
	Color      string
	Style      string
	ArrowStart bool
	ArrowEnd   bool
}

type templateDef struct {
	Info  TemplateInfo
	Nodes []templateNode
	Edges []templateEdge
}

func sticky(id int64, x, y, w, h float64, color, title, body string) templateNode {
	return templateNode{TempID: id, Kind: "sticky", X: x, Y: y, W: w, H: h, Color: color, Title: title, Body: body, Z: 2}
}

func shape(id int64, x, y, w, h float64, color, title, body string) templateNode {
	return templateNode{TempID: id, Kind: "shape", Shape: "round", X: x, Y: y, W: w, H: h, Color: color, Title: title, Body: body, Z: 2}
}

func shapeAs(id int64, shape string, x, y, w, h float64, color, title, body string) templateNode {
	return templateNode{TempID: id, Kind: "shape", Shape: shape, X: x, Y: y, W: w, H: h, Color: color, Title: title, Body: body, Z: 2}
}

func chart(id int64, chartType string, x, y, w, h float64, color, title, body string) templateNode {
	return templateNode{TempID: id, Kind: "chart", Shape: chartType, X: x, Y: y, W: w, H: h, Color: color, Title: title, Body: body, Z: 2}
}

func frame(id int64, x, y, w, h float64, color, title string) templateNode {
	return templateNode{TempID: id, Kind: "frame", Shape: "rect", X: x, Y: y, W: w, H: h, Color: color, Title: title, Z: 0}
}

func arrow(from, to int64, label string) templateEdge {
	return templateEdge{From: from, To: to, Label: label, Color: "#64748b", Style: "solid", ArrowEnd: true}
}

func flowEdge(from, to int64, label, color, style string) templateEdge {
	return templateEdge{From: from, To: to, Label: label, Color: color, Style: style, ArrowEnd: true}
}

var templateDefs = []templateDef{
	{
		Info: TemplateInfo{
			ID: "blank", Name: "Blank canvas", Category: "Start fresh",
			Description: "An open canvas. Add notes, frames, shapes and connectors as you think.",
			Background:  "dots", Accent: "#4f46e5",
		},
	},
	{
		Info: TemplateInfo{
			ID: "mindmap", Name: "Mind map", Category: "Ideation",
			Description: "A central idea with four connected branches for fast exploration.",
			Background:  "dots", Accent: "#7c3aed",
		},
		Nodes: []templateNode{
			sticky(1, 520, 280, 260, 160, "#e6dcff", "Core idea", "Write the central topic here"),
			sticky(2, 120, 80, 260, 150, "#fff3bf", "Why it matters", "Motivation and outcome"),
			sticky(3, 920, 80, 260, 150, "#d1fae5", "Who it helps", "People, clients or users"),
			sticky(4, 120, 500, 260, 150, "#dbeafe", "What to build", "Key pieces and experiments"),
			sticky(5, 920, 500, 260, 150, "#ffe0cc", "Next steps", "First actions and owners"),
		},
		Edges: []templateEdge{
			arrow(1, 2, ""), arrow(1, 3, ""), arrow(1, 4, ""), arrow(1, 5, ""),
		},
	},
	{
		Info: TemplateInfo{
			ID: "business-model", Name: "Business model canvas", Category: "Business",
			Description: "Nine planning blocks for a product, service or company.",
			Background:  "grid", Accent: "#b45309",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1120, 760, "#fef3c7", "Business Model Canvas"),
			shape(2, 80, 110, 320, 180, "#dbeafe", "Problem", "Top three customer problems"),
			shape(3, 440, 110, 320, 180, "#d1fae5", "Solution", "How you solve each problem"),
			shape(4, 800, 110, 320, 180, "#e6dcff", "Unique value", "Why people choose you"),
			shape(5, 80, 330, 320, 180, "#ffe0cc", "Customer segments", "Who you serve first"),
			shape(6, 440, 330, 320, 180, "#cffafe", "Channels", "How you reach and sell"),
			shape(7, 800, 330, 320, 180, "#ffd6e7", "Revenue streams", "Pricing and recurring income"),
			shape(8, 80, 550, 320, 180, "#ecfccb", "Key metrics", "Numbers that prove progress"),
			shape(9, 440, 550, 320, 180, "#fee2e2", "Cost structure", "Fixed and variable costs"),
			shape(10, 800, 550, 320, 180, "#fff3bf", "Unfair advantage", "What is hard to copy"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "project-roadmap", Name: "Project roadmap", Category: "Planning",
			Description: "Now, next and later lanes to sequence work quickly.",
			Background:  "grid", Accent: "#2563eb",
		},
		Nodes: []templateNode{
			frame(1, 60, 100, 340, 560, "#dbeafe", "Now"),
			frame(2, 430, 100, 340, 560, "#e6dcff", "Next"),
			frame(3, 800, 100, 340, 560, "#dcfce7", "Later"),
			sticky(4, 90, 180, 280, 140, "#fff3bf", "Current priority", "The one outcome that matters this week"),
			sticky(5, 90, 360, 280, 140, "#ffe0cc", "Open decisions", "What needs a call?"),
			sticky(6, 460, 180, 280, 140, "#e6dcff", "Upcoming bet", "Validate after the current priority"),
			sticky(7, 460, 360, 280, 140, "#cffafe", "Dependencies", "People, data or tools needed"),
			sticky(8, 830, 180, 280, 140, "#d1fae5", "Future idea", "Park promising ideas here"),
			sticky(9, 830, 360, 280, 140, "#fff3bf", "Revisit trigger", "When should this move up?"),
		},
		Edges: []templateEdge{
			arrow(1, 2, "when ready"),
			arrow(2, 3, "park for later"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "skill-roadmap", Name: "Skill roadmap", Category: "Growth",
			Description: "Turn a skill into a learning path with proof of progress.",
			Background:  "dots", Accent: "#6d3fc0",
		},
		Nodes: []templateNode{
			frame(1, 50, 50, 1100, 620, "#ede9fe", "Skill roadmap"),
			shape(2, 90, 160, 230, 150, "#dbeafe", "Foundation", "Core concepts and vocabulary"),
			shape(3, 360, 160, 230, 150, "#d1fae5", "Guided practice", "Exercises with feedback"),
			shape(4, 630, 160, 230, 150, "#fff3bf", "Real project", "Apply it to real work"),
			shape(5, 900, 160, 200, 150, "#ffd6e7", "Proof & share", "Portfolio, certificate, case study"),
			sticky(6, 90, 420, 330, 160, "#fff3bf", "Resources to collect", "Courses, books, people to ask"),
			sticky(7, 520, 420, 330, 160, "#cffafe", "Milestones", "How will you know you improved?"),
		},
		Edges: []templateEdge{
			arrow(2, 3, "learn"), arrow(3, 4, "apply"), arrow(4, 5, "show"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "retrospective", Name: "Retrospective", Category: "Team & solo",
			Description: "Reflect on what worked, what to improve and what to do next.",
			Background:  "dots", Accent: "#0f7a7a",
		},
		Nodes: []templateNode{
			frame(1, 60, 90, 330, 560, "#dcfce7", "Went well"),
			frame(2, 430, 90, 330, 560, "#fee2e2", "Improve"),
			frame(3, 800, 90, 330, 560, "#dbeafe", "Action items"),
			sticky(4, 90, 180, 270, 150, "#d1fae5", "What worked", "Keep doing this"),
			sticky(5, 460, 180, 270, 150, "#ffd6e7", "Friction", "What slowed us down?"),
			sticky(6, 830, 180, 270, 150, "#dbeafe", "Experiment", "One change for next cycle"),
			sticky(7, 830, 380, 270, 150, "#fff3bf", "Owner & date", "Who does it and by when?"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "swot", Name: "SWOT analysis", Category: "Strategy",
			Description: "Four quadrants for strengths, weaknesses, opportunities and threats.",
			Background:  "grid", Accent: "#b83a6b",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1120, 760, "#fff7ed", "SWOT analysis"),
			shape(2, 80, 120, 480, 280, "#d1fae5", "Strengths", "Internal advantages and assets"),
			shape(3, 600, 120, 480, 280, "#fee2e2", "Weaknesses", "Internal gaps and risks"),
			shape(4, 80, 450, 480, 280, "#dbeafe", "Opportunities", "External openings to pursue"),
			shape(5, 600, 450, 480, 280, "#fef3c7", "Threats", "External pressures to watch"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "weekly-plan", Name: "Weekly plan", Category: "Planning",
			Description: "Monday to Friday lanes for a clear, focused week.",
			Background:  "plain", Accent: "#157f52",
		},
		Nodes: []templateNode{
			frame(1, 50, 80, 208, 620, "#f1f5f9", "Monday"),
			frame(2, 278, 80, 208, 620, "#f1f5f9", "Tuesday"),
			frame(3, 506, 80, 208, 620, "#f1f5f9", "Wednesday"),
			frame(4, 734, 80, 208, 620, "#f1f5f9", "Thursday"),
			frame(5, 962, 80, 208, 620, "#f1f5f9", "Friday"),
			sticky(6, 78, 160, 152, 120, "#fff3bf", "Priority", ""),
			sticky(7, 306, 160, 152, 120, "#dbeafe", "Priority", ""),
			sticky(8, 534, 160, 152, 120, "#d1fae5", "Priority", ""),
			sticky(9, 762, 160, 152, 120, "#ffe0cc", "Priority", ""),
			sticky(10, 990, 160, 152, 120, "#ffd6e7", "Priority", ""),
			sticky(11, 50, 730, 420, 110, "#ecfccb", "Weekly focus", "The one theme for this week"),
			sticky(12, 500, 730, 420, 110, "#e6dcff", "Review", "What should carry into next week?"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "strategy-page", Name: "Strategy on a page", Category: "Strategy",
			Description: "Connect a north star to customers, value, metrics and initiatives.",
			Background:  "dots", Accent: "#2856b8",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1120, 760, "#eff6ff", "Strategy on a page"),
			shape(2, 430, 300, 340, 170, "#e6dcff", "North star", "The outcome we are aiming for"),
			shape(3, 100, 130, 290, 160, "#dbeafe", "Customers", "Who we serve and why"),
			shape(4, 810, 130, 290, 160, "#d1fae5", "Value", "Promise we make and keep"),
			shape(5, 100, 520, 290, 160, "#fff3bf", "Metrics", "How we measure progress"),
			shape(6, 810, 520, 290, 160, "#ffe0cc", "Initiatives", "Bet that moves the needle"),
		},
		Edges: []templateEdge{
			arrow(2, 3, "serves"), arrow(2, 4, "delivers"), arrow(2, 5, "measures"), arrow(2, 6, "funds"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "project-tree", Name: "Project flow tree", Category: "Flow",
			Description: "A project root with SEO, SMM and nested workstreams. Grow any branch with the + handles.",
			Background:  "dots", Accent: "#6d3fc0",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1320, 740, "#f5f3ff", "Project flow"),
			shapeAs(2, "round", 560, 110, 280, 96, "#ede9fe", "Project name", "Search growth · Social growth"),
			shapeAs(3, "process", 230, 310, 240, 88, "#dbeafe", "SEO", "Search engine growth"),
			shapeAs(4, "process", 950, 310, 240, 88, "#d1fae5", "SMM", "Social media growth"),
			shapeAs(5, "process", 64, 500, 180, 84, "#dbeafe", "Keyword research", "Search intent"),
			shapeAs(6, "process", 260, 500, 180, 84, "#dbeafe", "On-page SEO", "Content & technical"),
			shapeAs(7, "process", 456, 500, 180, 84, "#dbeafe", "Content plan", "Topics & briefs"),
			shapeAs(8, "process", 784, 500, 180, 84, "#d1fae5", "Content calendar", "Monthly schedule"),
			shapeAs(9, "process", 980, 500, 180, 84, "#d1fae5", "Paid campaigns", "Acquisition"),
			shapeAs(10, "process", 1176, 500, 180, 84, "#d1fae5", "Community", "Engagement"),
			shapeAs(11, "process", 200, 648, 140, 76, "#e6dcff", "Technical audit", "Crawl & speed"),
			shapeAs(12, "process", 356, 648, 140, 76, "#e6dcff", "Internal links", "Site structure"),
			shapeAs(13, "process", 924, 648, 140, 76, "#e6dcff", "Ad creatives", "Hooks & visuals"),
			shapeAs(14, "process", 1080, 648, 140, 76, "#e6dcff", "Retargeting", "Warm audiences"),
		},
		Edges: []templateEdge{
			arrow(2, 3, "SEO"), arrow(2, 4, "SMM"),
			arrow(3, 5, ""), arrow(3, 6, ""), arrow(3, 7, ""),
			arrow(4, 8, ""), arrow(4, 9, ""), arrow(4, 10, ""),
			arrow(6, 11, ""), arrow(6, 12, ""),
			arrow(9, 13, ""), arrow(9, 14, ""),
		},
	},
	{
		Info: TemplateInfo{
			ID: "flowchart", Name: "Decision flowchart", Category: "Flow",
			Description: "Start, process and decision branches with YES/NO paths and review loops.",
			Background:  "grid", Accent: "#2856b8",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1320, 840, "#eff6ff", "SEO growth flow"),
			shapeAs(2, "terminator", 580, 96, 200, 64, "#d1fae5", "Start", "Audit request"),
			shapeAs(3, "process", 500, 204, 360, 84, "#dbeafe", "Check Google rankings", "Current position and keywords"),
			shapeAs(4, "diamond", 480, 332, 400, 170, "#fef3c7", "Ranked in top 5?", "Decision point"),
			shapeAs(5, "process", 116, 590, 300, 92, "#d1fae5", "Promote & build brand", "PR, links, content and social proof"),
			shapeAs(6, "diamond", 920, 332, 360, 170, "#fef3c7", "Can we compete?", "Decision point"),
			shapeAs(7, "process", 500, 590, 300, 92, "#dbeafe", "Build authority content", "Helpful content, links and digital PR"),
			shapeAs(8, "process", 990, 590, 280, 92, "#ffe0cc", "Pick new keywords", "Reposition offers and profiles"),
			shapeAs(9, "terminator", 580, 764, 200, 64, "#d1fae5", "End", "Review again next month"),
		},
		Edges: []templateEdge{
			arrow(2, 3, ""), arrow(3, 4, ""),
			flowEdge(4, 5, "YES", "#157f52", "solid"),
			flowEdge(4, 6, "NO", "#b83a6b", "solid"),
			flowEdge(6, 7, "YES", "#157f52", "solid"),
			flowEdge(6, 8, "NO", "#b83a6b", "solid"),
			arrow(5, 9, "launch"),
			flowEdge(7, 3, "recheck", "#4f46e5", "dashed"),
			arrow(8, 9, "pivot"),
		},
	},
	{
		Info: TemplateInfo{
			ID: "kpi-dashboard", Name: "KPI dashboard", Category: "Analytics",
			Description: "Bar, donut, line and progress charts arranged as a one-page metrics canvas.",
			Background:  "dots", Accent: "#4f46e5",
		},
		Nodes: []templateNode{
			frame(1, 40, 40, 1200, 800, "#f1f5f9", "KPI dashboard"),
			chart(2, "bar", 90, 120, 420, 290, "#4f46e5", "Quarterly revenue", "Q1 | 42\nQ2 | 58\nQ3 | 66\nQ4 | 84"),
			chart(3, "donut", 550, 120, 360, 290, "#0f7a7a", "Revenue mix", "Enterprise | 46\nMid-market | 32\nSMB | 22"),
			chart(4, "line", 90, 450, 420, 280, "#2856b8", "Pipeline trend", "Jan | 24\nFeb | 38\nMar | 32\nApr | 51\nMay | 67\nJun | 78"),
			chart(5, "progress", 550, 450, 360, 280, "#157f52", "Initiative progress", "Research | 85\nDesign | 60\nBuild | 40\nLaunch | 15"),
			sticky(6, 955, 130, 230, 190, "#fff3bf", "Headline", "Add the single number everyone should remember"),
			sticky(7, 955, 360, 230, 190, "#ffe0cc", "Watch this", "What could change the trend next quarter?"),
			sticky(8, 955, 590, 230, 150, "#e6dcff", "Next review", "Set a date to revisit these charts"),
		},
	},
}

func templateByID(id string) (templateDef, bool) {
	for _, t := range templateDefs {
		if t.Info.ID == id {
			return t, true
		}
	}
	return templateDef{}, false
}
