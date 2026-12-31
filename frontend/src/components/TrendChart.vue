<script setup lang="ts">
import { ref,onMounted,onBeforeUnmount,watch } from 'vue';
import { init,use,type EChartsType } from 'echarts/core';
import { BarChart,LineChart } from 'echarts/charts';
import { GridComponent,TooltipComponent,LegendComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
use([BarChart,LineChart,GridComponent,TooltipComponent,LegendComponent,CanvasRenderer]);
const props=defineProps<{rows:any[];currency:string}>(), root=ref<HTMLElement>();let chart:EChartsType|undefined,observer:ResizeObserver;
function draw(){chart?.setOption({color:['#d4d4d8','#005bff'],textStyle:{fontFamily:'Inter, Noto Sans SC, sans-serif',color:'#71717a'},tooltip:{trigger:'axis'},legend:{bottom:0,data:['订单量','销售额'],textStyle:{color:'#71717a',fontSize:11}},grid:{left:48,right:55,top:25,bottom:52},xAxis:{type:'category',data:props.rows.map(r=>r.date?.slice(5,10)),axisLine:{lineStyle:{color:'#e4e4e7'}},axisLabel:{color:'#71717a',fontFamily:'JetBrains Mono',fontSize:10}},yAxis:[{type:'value',minInterval:1,splitLine:{lineStyle:{color:'#e4e4e7',type:'dashed'}}},{type:'value',splitLine:{show:false},axisLabel:{color:'#71717a'}}],series:[{name:'订单量',type:'bar',barMaxWidth:16,itemStyle:{borderRadius:[3,3,0,0]},data:props.rows.map(r=>Number(r.orders))},{name:'销售额',type:'line',yAxisIndex:1,data:props.rows.map(r=>Number(r.revenue)),lineStyle:{width:2},symbolSize:5,smooth:false}]},true);}
onMounted(()=>{if(root.value){chart=init(root.value);observer=new ResizeObserver(()=>chart?.resize());observer.observe(root.value);draw();}});watch(()=>[props.rows,props.currency],draw);onBeforeUnmount(()=>{observer?.disconnect();chart?.dispose();});
</script>
<template><div ref="root" class="trend-chart" aria-label="订单与销售趋势图" role="img"/></template>

