package com.dreamecho.player

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Shader
import android.view.View
import com.dreamecho.player.application.NativeCapabilities
import com.dreamecho.player.domain.StaticStagePose
import com.dreamecho.player.domain.StaticStageSnapshot

/** Original native vector scene. No network assets, WebView or executable art. */
class DreamEchoSceneView(context: Context) : View(context) {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
    private var snapshot: StaticStageSnapshot? = null

    init {
        contentDescription = "The island observatory at blue hour"
        accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_NONE
        isSaveEnabled = false
        minimumHeight = (240 * this.resources.displayMetrics.density).toInt()
    }

    fun stage(value: StaticStageSnapshot?) {
        if (snapshot == value) return
        snapshot = value
        contentDescription =
            if (value == null) "The island observatory at blue hour"
            else
                value.roster.joinToString(". ") { id ->
                    val name = NativeCapabilities.fixtureSpeakerName(id) ?: value.label(id)
                    val pose = value.expressions[id]
                    val strength =
                        if (pose == null || pose.bucket == "neutral") "" else "${pose.bucket} "
                    val gesture =
                        value.gestureLabel(id)?.let { "; latest stage direction: $it" } ?: ""
                    "$name: $strength${value.expressionLabel(id)}$gesture"
                }
        val height =
            (maxOf(248, ((value?.roster?.size ?: 0) + 2) / 3 * 132 + 90) *
                    this.resources.displayMetrics.density)
                .toInt()
        if (minimumHeight != height) {
            minimumHeight = height
            this.requestLayout()
        }
        this.invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val w = this.width.toFloat()
        val h = this.height.toFloat()
        paint.shader =
            LinearGradient(
                0f,
                0f,
                0f,
                h,
                Color.rgb(28, 38, 61),
                Color.rgb(55, 81, 93),
                Shader.TileMode.CLAMP,
            )
        canvas.drawRect(0f, 0f, w, h, paint)
        paint.shader = null
        paint.color = Color.rgb(237, 219, 167)
        canvas.drawCircle(w * .78f, h * .18f, h * .065f, paint)
        paint.color = Color.rgb(24, 42, 55)
        val sea =
            Path().apply {
                this.moveTo(0f, h * .7f)
                this.lineTo(w * .2f, h * .61f)
                this.lineTo(w * .51f, h * .75f)
                this.lineTo(w * .8f, h * .65f)
                this.lineTo(w, h * .72f)
                this.lineTo(w, h)
                this.lineTo(0f, h)
                this.close()
            }
        canvas.drawPath(sea, paint)
        paint.color = Color.rgb(212, 206, 185)
        canvas.drawRect(w * .72f, h * .42f, w * .78f, h * .76f, paint)
        paint.color = Color.rgb(227, 194, 117)
        canvas.drawRect(w * .71f, h * .38f, w * .79f, h * .44f, paint)
        paint.color = Color.rgb(42, 48, 63)
        val roof =
            Path().apply {
                this.moveTo(w * .7f, h * .38f)
                this.lineTo(w * .75f, h * .31f)
                this.lineTo(w * .8f, h * .38f)
                this.close()
            }
        canvas.drawPath(roof, paint)
        val stage = snapshot ?: return
        val count = stage.roster.size
        val columns = minOf(3, count)
        val cell = w / columns
        val rowHeight = 132f * this.resources.displayMetrics.density
        for ((index, id) in stage.roster.withIndex()) {
            val name = NativeCapabilities.fixtureSpeakerName(id) ?: stage.label(id)
            val known = NativeCapabilities.fixtureSpeakerName(id)
            val x = cell * ((index % columns) + .5f)
            val y = 75f * this.resources.displayMetrics.density + (index / columns) * rowHeight
            val size = minOf(cell * .65f, rowHeight * .55f)
            avatar(
                canvas,
                x,
                y,
                size,
                when (known) {
                    "MIRA" -> Color.rgb(86, 103, 116)
                    "ELIAS" -> Color.rgb(76, 88, 91)
                    else -> Color.rgb(86, 86, 105)
                },
                stage.dialogue?.characterId == id,
                if (known != null) stage.expressions[id] else null,
            )
            paint.color = Color.WHITE
            paint.textAlign = Paint.Align.CENTER
            paint.textSize = 11f * this.resources.displayMetrics.density
            canvas.drawText(name, x, y + size * 1.52f, paint)
            val pose = stage.expressions[id]
            val expression =
                if (pose == null || pose.bucket == "neutral") stage.expressionLabel(id)
                else "${pose.bucket} ${stage.expressionLabel(id)}"
            canvas.drawText(expression, x, y + size * 1.52f + paint.textSize * 1.25f, paint)
            stage.gestureLabel(id)?.let { label ->
                canvas.drawText(
                    "Latest: $label",
                    x,
                    y + size * 1.52f + paint.textSize * 2.5f,
                    paint,
                )
            }
        }
    }

    private fun avatar(
        c: Canvas,
        x: Float,
        y: Float,
        size: Float,
        color: Int,
        active: Boolean,
        pose: StaticStagePose?,
    ) {
        paint.color = color
        c.drawOval(x - size * .45f, y, x + size * .45f, y + size * 1.4f, paint)
        paint.color = Color.rgb(225, 195, 177)
        c.drawCircle(x, y, size * .33f, paint)
        if (active) {
            paint.style = Paint.Style.STROKE
            paint.strokeWidth = 3 * this.resources.displayMetrics.density
            paint.color = Color.rgb(222, 188, 122)
            c.drawCircle(x, y, size * .4f, paint)
            paint.style = Paint.Style.FILL
        }
        face(c, x, y, size, pose)
    }

    private fun face(c: Canvas, x: Float, y: Float, size: Float, pose: StaticStagePose?) {
        val value = pose?.value ?: "neutral"
        val strength =
            when (pose?.bucket) {
                "subtle" -> .65f
                "normal" -> 1f
                "strong" -> 1.3f
                else -> 0f
            }
        paint.color = Color.rgb(42, 36, 43)
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = maxOf(1f, size * .025f)
        val eyeY = y - size * .055f
        for (side in listOf(-1f, 1f)) {
            val eyeX = x + side * size * .12f
            if (value == "surprised")
                c.drawCircle(eyeX, eyeY, size * (.025f + .012f * strength), paint)
            else c.drawLine(eyeX - size * .025f, eyeY, eyeX + size * .025f, eyeY, paint)
            if (value == "angry" || value == "concerned") {
                val tilt = (if (value == "angry") 1 else -1) * side * size * .035f * strength
                c.drawLine(
                    eyeX - size * .05f,
                    eyeY - size * .065f - tilt,
                    eyeX + size * .05f,
                    eyeY - size * .065f + tilt,
                    paint,
                )
            }
        }
        val mouthY = y + size * .11f
        if (value == "surprised")
            c.drawOval(
                x - size * .04f,
                mouthY - size * .035f,
                x + size * .04f,
                mouthY + size * .045f * strength,
                paint,
            )
        else {
            val curve =
                when (value) {
                    "smile" -> size * .09f * strength
                    "sad",
                    "concerned",
                    "angry" -> -size * .06f * strength
                    else -> 0f
                }
            val mouth =
                Path().apply {
                    this.moveTo(x - size * .105f, mouthY)
                    this.quadTo(x, mouthY + curve, x + size * .105f, mouthY)
                }
            c.drawPath(mouth, paint)
        }
        paint.style = Paint.Style.FILL
    }
}
