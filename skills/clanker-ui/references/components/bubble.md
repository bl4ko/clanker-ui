# Bubble (`bubble`)

Group `chat`. Needs `core`. CSS only.

| Part | Write | State |
| --- | --- | --- |
| `bubble` (root) | `data-align` `end`, `start`; `data-variant` `default`, `destructive`, `ghost`, `muted`, `outline`, `secondary`, `tinted` |  |
| `bubble-reactions` | `data-align` `end`, `start`; `data-side` `bottom`, `top` |  |

Other parts: `bubble-content`, `bubble-group`.

## Full text

### Message, Bubble, Marker

```html
<div data-slot="message" data-align="end">
  <div data-slot="message-avatar"><span data-slot="avatar"><img data-slot="avatar-image" src="me.png" alt="@me"><span data-slot="avatar-fallback">ME</span></span></div>
  <div data-slot="message-content">
    <div data-slot="message-header">Olivia</div>
    <div data-slot="bubble" data-variant="muted"><div data-slot="bubble-content">Deploying to prod.</div></div>
    <div data-slot="message-footer">Delivered</div>
  </div>
</div>
```

`message-group` stacks messages from one sender. Bubble variants: `default`, `secondary`, `muted`, `tinted`, `outline`, `ghost`, `destructive`; `bubble-group`; `bubble-reactions` (`data-side`, `data-align`). `<div data-slot="marker" data-variant="separator|border" role="status">` with `marker-icon` and `marker-content`. CSS only.
