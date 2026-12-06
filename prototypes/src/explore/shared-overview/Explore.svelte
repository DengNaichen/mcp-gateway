<script lang="ts">
  import Compare from '../../lib/Compare.svelte'
  import Panel from './Panel.svelte'
</script>

<Compare variants={[{ id: 'baseline', label: '当前版本', component: Panel }, { id: 'comparison', label: '独立对照', component: Panel }]} />
