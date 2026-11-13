# 🔧 Web UI Fix Instructions

## Problem:
Services section is placed OUTSIDE the main `<template x-if="agent">` block, so it never displays.

## Solution:

### File: `control-plane-go/templates/pages/agent-detail.html`

**Step 1:** Find the line (around line 161):
```html
                </div>
            </div>

        </div>
    </template>
</div>
```

**Step 2:** The Services section (starting with `<!-- Services Section -->`) is currently AFTER `</div></template></div>`.

**Step 3:** Move the ENTIRE Services section (from `<!-- Services Section -->` to its closing `</div></div></div>`) to BEFORE the line `        </div>` (the one before `</template>`).

**Correct structure should be:**
```html
            <!-- Command Execution Widget -->
            <div class="row mt-4">
                ...command execution widget...
            </div>

            <!-- Services Section -->
            <div class="row mt-4">
                ...services table...
            </div>

        </div>  <!-- This closes the main content -->
    </template>  <!-- This closes x-if="agent" -->
</div>  <!-- This closes x-data="agentDetail()" -->
<script>
    ...JavaScript functions...
</script>
{{end}}
```

## Quick Fix (Alternative):

If moving is too complex, just **delete** the entire Services section after `</template></div>` and rebuild Control Plane. The servicesManager() function is already in the JavaScript, you just need to add the HTML inside the template.

## After Fix:
1. Rebuild Control Plane: `go build -o ../go-deployment/control-plane ./cmd/server/`
2. Restart container: `docker-compose restart control-plane`
3. Refresh browser
4. Services table should now appear below Execute Command section