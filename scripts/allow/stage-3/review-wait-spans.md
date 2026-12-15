---
story: review-wait-spans
kind: stage
---

# outcomes gains a last column, review_wait_spans

outcomes' header gains `review_wait_spans` after `green_to_review_min`, and every row gains one cell at its end.
The cell lists each review-wait piece of the build as `<from>-<to>`, in whole minutes after its start, joined by `;`.
It is empty where `review_wait_min` is empty or 0.
Every fixture that prints outcomes' rows shows the extra column; flow and dataset read columns by name, so their output is unchanged.

## outcomes stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_since stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0									
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0										
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_gh_down stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	0			1	<time>	100000	1000	20000	10000								e1			0							0.23	haiku:0.23	226000							1500	1560	
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1			0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	0			1	<time>	80000	1000	20000	8000								e1			0							0.09	sonnet:0.09	33000							1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2			0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0			2	<time>	70000	1000	20000	7000								e2			0							0.00		0									
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0			1	<time>	90000	1000	20000	9000								e2			0							0.00		0							0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0			1	<time>	20000	1000	20000	2000								e2			0							0.00		0							0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	0			2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2			0							0.00		0									
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	0			1	<time>	100000	1000	20000	10000								e1			0							0.23	haiku:0.23	226000							1500	1560		
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1			0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	0			1	<time>	80000	1000	20000	8000								e1			0							0.09	sonnet:0.09	33000							1500	1500		
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2			0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0			2	<time>	70000	1000	20000	7000								e2			0							0.00		0										
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0			1	<time>	90000	1000	20000	9000								e2			0							0.00		0							0	10140		
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0			1	<time>	20000	1000	20000	2000								e2			0							0.00		0							0	14460		
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	0			2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2			0							0.00		0										
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_cache stdout

```diff
 run 1
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30				
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
-2026-11-07	gamma	code		code	opus	high			0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	3													e2	<time>	true	0			<time>		120	0									1			
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30					60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
+2026-11-07	gamma	code		code	opus	high			0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	3													e2	<time>	true	0			<time>		120	0									1				
```

## outcomes_cache_open stdout

```diff
 run 1
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		false	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	OPEN	1	<time>	80000	1000	20000	8000								e1		false	0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	0	90	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		false	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	OPEN	1	<time>	80000	1000	20000	8000								e1		false	0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							1500	1500		
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	0	90	0	30	1				60-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		false	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	OPEN	1	<time>	80000	1000	20000	8000								e1		false	0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	0	90	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		false	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	OPEN	1	<time>	80000	1000	20000	8000								e1		false	0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							1500	1500		
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	0	90	0	30	1				60-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_cache_bad stdout

```diff
 run 1
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_cache_off stdout

```diff
 run 1
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_kinds stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	docs		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	docs		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0			1	<time>	90000	1000	20000	9000								e2			0							0.00		0							0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	0			2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2			0							0.00		0									
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
-2026-11-18	ghost			code	opus	high			0	0	0	0	0			1																0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	docs		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	docs		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0			1	<time>	90000	1000	20000	9000								e2			0							0.00		0							0	10140		
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	0			2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2			0							0.00		0										
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
+2026-11-18	ghost			code	opus	high			0	0	0	0	0			1																0																			
```

## outcomes_empty_text stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta			code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled										0							0.00		0							0	1380	
-2026-11-04	beta			code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000											0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							0	1500	
-2026-11-06	gamma			code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled										0							0.00		0									
-2026-11-07	gamma			code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000											0			<time>	60		0	0.00		0									
-2026-11-08	delta			code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000											0			<time>	120		0	0.00		0							0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two			code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000											0			<time>	60		0	0.00		0							0	14460	
-2026-11-16	delta			escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>					0	code-review:1		<time>			0	0.00		0									
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta			code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled										0							0.00		0							0	1380		
+2026-11-04	beta			code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000											0	codex:1		<time>	60		0	0.09	sonnet:0.09	33000							0	1500		
+2026-11-06	gamma			code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled										0							0.00		0										
+2026-11-07	gamma			code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000											0			<time>	60		0	0.00		0										
+2026-11-08	delta			code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000											0			<time>	120		0	0.00		0							0	10140		
+2026-11-11	outcomes-story-with-a-name-past-thirty-two			code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000											0			<time>	60		0	0.00		0							0	14460		
+2026-11-16	delta			escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>					0	code-review:1		<time>			0	0.00		0										
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_body stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_join_body stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1			
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0			
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60	0	1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0	1	1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30	1				60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0						0				
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

## outcomes_join_body_gh_down stdout

```diff
-date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min
-2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60		1500	1560	5
-2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380	
-2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0		1500	1500	
-2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0									
-2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30				
-2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140	
-2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460	
-2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0									
-2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																		
+date	slug	kind	risk	role	model	effort	cost_usd	tokens	tells_findings	tells_nudge	tells_resume	closes	findings_fixed	pr	pr_state	attempts	started	tokens_input	tokens_cache_write	tokens_cache_read	tokens_output	close_cause	escalate_at	dialog_at	dialog	escalated_at	reset_at	drop_at	epic	merged_at	story_merged	findings_declined	findings_fixed_by	findings_declined_by	pr_created_at	start_to_pr_min	pr_to_merge_min	main_merges	subagent_cost_usd	subagent_cost_by_model	subagent_tokens	building_min	ci_min	review_wait_min	fixing_min	merge_wait_min	rework	held_min	ready_wait_min	green_to_review_min	review_wait_spans
+2026-11-02	alpha	code	low	code	opus	high	0.61	131000	2	1	1	1	2	https://github.com/o/r/pull/1	MERGED	1	<time>	100000	1000	20000	10000								e1	<time>	true	1	codex:2	fallback:1	<time>	120	180	1	0.23	haiku:0.23	226000	120	30	60	30	60		1500	1560	5	120-125;155-180;210-240
+2026-11-04	beta	code		code-sonnet	sonnet	medium	0.16	76000	0	0	0	1	0			1	<time>	50000	1000	20000	5000	step-up:stalled							e1		true	0							0.00		0							1380	1380		
+2026-11-04	beta	code		code	opus	high	0.49	109000	0	0	0	0	1	https://github.com/o/r/pull/2	MERGED	1	<time>	80000	1000	20000	8000								e1	<time>	true	0	codex:1		<time>	60	1320	0	0.09	sonnet:0.09	33000	60	20	1300	0	0		1500	1500		60-65;85-1380
+2026-11-06	gamma	code		code	opus	high	0.37	87000	0	0	0	1	0			1	<time>	60000	1000	20000	6000	stalled							e2		true	0							0.00		0										
+2026-11-07	gamma	code		code	opus	high	0.43	98000	0	0	0	0	0	https://github.com/o/r/pull/3	MERGED	2	<time>	70000	1000	20000	7000								e2	<time>	true	0			<time>	60	120	0	0.00		0	60	15	75	0	30					60-65;80-150
+2026-11-08	delta	code	high	code	opus	high	0.55	120000	0	0	0	0	0	https://github.com/o/r/pull/4	MERGED	1	<time>	90000	1000	20000	9000								e2	<time>	true	0			<time>	120	240	0	0.00		0	120	25	215	0	0		0	10140		120-125;150-360
+2026-11-11	outcomes-story-with-a-name-past-thirty-two	docs		code-risky	opus	xhigh	0.13	43000	0	0	0	0	0	https://github.com/o/r/pull/5	MERGED	1	<time>	20000	1000	20000	2000								e2	<time>	true	0			<time>	60	8640	0	0.00		0	60	0	8640	0	0		0	14460		60-8700
+2026-11-16	delta	code	high	escalate	fable	xhigh	0.51	65000	0	0	0	0	1	https://github.com/o/r/pull/4	MERGED	2	<time>	40000	1000	20000	4000		<time>	<time>	accepted	<time>	<time>		e2	<time>	true	0	code-review:1		<time>		240	0	0.00		0										
+2026-11-16	outcomes-story-with-a-name-past-			escalate	fable	xhigh			0	0	0	0	0			1							<time>					<time>				0																			
```

