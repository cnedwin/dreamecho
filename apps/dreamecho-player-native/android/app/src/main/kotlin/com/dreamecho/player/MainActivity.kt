package com.dreamecho.player

import android.app.Activity
import android.app.AlertDialog
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.InputType
import android.view.View
import android.view.WindowManager
import android.widget.*
import com.dreamecho.player.adapters.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*
import java.lang.Runnable
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

class MainActivity : Activity() {
    @Volatile private var controller: PlayerController? = null
    @Volatile private var preferences: PreferenceController? = null
    private var settings: SettingsDialog? = null
    private lateinit var account: TextView
    private lateinit var accountSettings: Button
    private val worker =
        ThreadPoolExecutor(
            1,
            1,
            0,
            TimeUnit.MILLISECONDS,
            ArrayBlockingQueue(4),
            ThreadPoolExecutor.AbortPolicy(),
        )
    private val busy = AtomicBoolean()
    private val handler = Handler(Looper.getMainLooper())
    private lateinit var status: TextView
    private lateinit var dialogue: TextView
    private lateinit var character: TextView
    private lateinit var scene: DreamEchoSceneView
    private lateinit var line: EditText
    private lateinit var enter: Button
    private lateinit var quote: Button
    private lateinit var inspect: Button
    private lateinit var next: Button
    private lateinit var credentialsPanel: LinearLayout
    private lateinit var token: EditText
    private var confirmation: AlertDialog? = null
    private var expiryTask: Runnable? = null
    private var expiryOwner: PlayerController? = null
    private var expiryAt: Long? = null
    private val poll =
        object : Runnable {
            override fun run() {
                val view = controller?.view()
                if (
                    view?.connected == true &&
                        view.resourceAuthorized &&
                        view.operation?.accepted != null &&
                        !busy.get()
                )
                    work { owner -> owner.refresh() }
                handler.postDelayed(this, 3000)
            }
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(null)
        this.window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        val root =
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                this.setBackgroundColor(Color.rgb(13, 22, 36))
                this.setPadding(dp(20), dp(18), dp(20), dp(24))
                importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
                isSaveEnabled = false
            }
        val scroll =
            ScrollView(this).apply {
                isFillViewport = true
                isSaveEnabled = false
                this.addView(root)
            }
        this.setContentView(scroll)
        root.addView(label("D R E A M E C H O", 14, Color.rgb(215, 181, 116)))
        root.addView(label("Every choice leaves an echo.", 26, Color.WHITE))
        account = label("DreamEcho account", 14, Color.rgb(169, 183, 196))
        root.addView(account)
        accountSettings =
            button("Account settings") {
                val owner = preferences
                if (owner != null && owner.view().connected) {
                    settings?.close()
                    settings =
                        SettingsDialog(this, owner) { action -> preferenceWork(owner, action) }
                    settings?.show()
                    if (owner.view().current == null) preferenceWork(owner) { owner.refresh() }
                }
            }
        root.addView(accountSettings)
        scene = DreamEchoSceneView(this)
        root.addView(scene, LinearLayout.LayoutParams(-1, -2))
        character = label("YOUR STORY", 13, Color.rgb(220, 186, 123))
        root.addView(character)
        dialogue =
            label(
                    "Enter your private world, then write a line to begin.",
                    20,
                    Color.rgb(236, 235, 228),
                )
                .apply { accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE }
        root.addView(dialogue)
        status =
            label("A trusted development connection is required.", 13, Color.rgb(169, 183, 196))
        root.addView(status)
        credentialsPanel = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        root.addView(credentialsPanel)
        val development = this.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
        if (development) {
            credentialsPanel.addView(label("DEVELOPMENT SESSION", 12, Color.rgb(215, 181, 116)))
            val endpoint = input("Core URL").apply { this.setText("http://10.0.2.2:8080") }
            credentialsPanel.addView(endpoint)
            val principal = input("Principal ID")
            credentialsPanel.addView(principal)
            val epoch =
                input("Session epoch").apply {
                    inputType = InputType.TYPE_CLASS_NUMBER
                    this.setText("0")
                }
            credentialsPanel.addView(epoch)
            token =
                input("Access token").apply {
                    inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
                }
            credentialsPanel.addView(token)
            val content = input("Published content hash")
            credentialsPanel.addView(content)
            credentialsPanel.addView(
                button("Connect trusted session") {
                    try {
                        confirmation?.dismiss()
                        confirmation = null
                        controller?.disconnect()
                        settings?.close()
                        settings = null
                        preferences = null
                        val vault = SessionVault()
                        vault.switch(
                            Credentials(
                                principal.text.toString(),
                                epoch.text.toString().toLong(),
                                token.text.toString(),
                            )
                        )
                        val binding = vault.capture()
                        var playerOwner: PlayerController? = null
                        val api =
                            CoreHttpAdapter(
                                HttpTransport(
                                    Endpoint(endpoint.text.toString(), true),
                                    onResourceDenied = {
                                        playerOwner?.denyResource()
                                        this.runOnUiThread { render() }
                                    },
                                ) {
                                    vault.clearIfCurrent(binding)
                                    this.runOnUiThread { render() }
                                }
                            )
                        playerOwner = PlayerController(vault, api, content.text.toString())
                        controller = playerOwner
                        var preferenceOwner: PreferenceController? = null
                        preferences =
                            PreferenceController(
                                vault,
                                PreferenceHttpAdapter(
                                    HttpTransport(
                                        Endpoint(endpoint.text.toString(), true),
                                        onResourceDenied = {
                                            preferenceOwner?.denyResource()
                                            this.runOnUiThread { render() }
                                        },
                                    ) {
                                        vault.clearIfCurrent(binding)
                                        this.runOnUiThread { render() }
                                    },
                                    binding.owner,
                                ),
                            )
                        preferenceOwner = preferences
                        token.text.clear()
                        credentialsPanel.visibility = View.GONE
                        render()
                        val initialPreferences = preferences
                        if (initialPreferences != null)
                            preferenceWork(initialPreferences) { initialPreferences.refresh() }
                    } catch (_: Exception) {
                        status.text = "The development session could not be admitted."
                    }
                }
            )
        } else
            credentialsPanel.addView(
                label(
                    "A production sign-in adapter has not been configured in this development slice.",
                    14,
                    Color.LTGRAY,
                )
            )
        enter = button("Enter story") { work { owner -> owner.enterWorld() } }
        root.addView(enter)
        line =
            input("Write your next line…").apply {
                minLines = 2
                maxLines = 5
            }
        root.addView(line)
        quote =
            button("Review quote") {
                val text = line.text.toString()
                work { owner ->
                    val offer = owner.requestQuote(text)
                    this.runOnUiThread { showQuote(owner, offer) }
                }
            }
        root.addView(quote)
        next =
            button("Continue scene") {
                try {
                    controller?.advance()
                } catch (_: ProtocolViolation) {}
                render()
            }
        root.addView(next)
        inspect =
            button("Inspect original operation") {
                work { owner ->
                    owner.inspect()
                    val recovered = owner.view().quote
                    if (recovered != null) this.runOnUiThread { showQuote(owner, recovered) }
                }
            }
        root.addView(inspect)
        root.addView(
            button("Disconnect and clear playback") {
                confirmation?.dismiss()
                confirmation = null
                controller?.disconnect()
                controller = null
                preferences?.disconnect()
                preferences = null
                settings?.close()
                settings = null
                line.text.clear()
                if (development) credentialsPanel.visibility = View.VISIBLE
                render()
            }
        )
        render()
    }

    override fun onStart() {
        super.onStart()
        handler.postDelayed(poll, 3000)
    }

    override fun onStop() {
        handler.removeCallbacks(poll)
        scheduleExpiry(null, null)
        confirmation?.dismiss()
        confirmation = null
        controller?.disconnect()
        controller = null
        preferences?.disconnect()
        preferences = null
        settings?.close()
        settings = null
        if (::line.isInitialized) line.text.clear()
        if (::token.isInitialized) token.text.clear()
        if (::dialogue.isInitialized) {
            if (this.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0)
                credentialsPanel.visibility = View.VISIBLE
            render()
        }
        super.onStop()
    }

    override fun onDestroy() {
        worker.shutdownNow()
        super.onDestroy()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        /* Credentials and private text never enter saved instance state. */
    }

    private fun work(action: (PlayerController) -> Unit) {
        val owner = controller ?: return
        if (!busy.compareAndSet(false, true)) return
        render()
        try {
            worker.execute {
                try {
                    if (controller === owner && owner.view().connected) action(owner)
                } catch (_: Exception) {
                    this.runOnUiThread {
                        if (controller === owner)
                            status.text =
                                "Request unavailable. Inspect the original operation before trying another write."
                    }
                } finally {
                    busy.set(false)
                    this.runOnUiThread { render() }
                }
            }
        } catch (_: Exception) {
            busy.set(false)
            render()
        }
    }

    private fun render() {
        if (!::enter.isInitialized) return
        val view = controller?.view()
        val connected = view?.connected == true
        val storyAuthorized = connected && view.resourceAuthorized
        val accountView = preferences?.view()
        account.text =
            accountView?.current?.address?.text?.let { address -> "DreamEcho account · $address" }
                ?: "DreamEcho account"
        accountSettings.isEnabled = connected && accountView?.connected == true && !busy.get()
        settings?.render()
        if (!connected) {
            confirmation?.dismiss()
            confirmation = null
            line.text.clear()
            if (::token.isInitialized) token.text.clear()
            if (this.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0)
                credentialsPanel.visibility = View.VISIBLE
        }
        if (!storyAuthorized) {
            confirmation?.dismiss()
            confirmation = null
        }
        scheduleExpiry(
            if (connected) controller else null,
            if (connected) view.presentationExpiresAtMillis else null,
        )
        enter.isEnabled =
            storyAuthorized && view.world == null && !view.worldCreationPending && !busy.get()
        quote.isEnabled =
            storyAuthorized &&
                view.world != null &&
                !view.quoteCreationPending &&
                !busy.get() &&
                view.operation?.state !in
                    setOf(
                        OperationState.QUEUED,
                        OperationState.SENDING,
                        OperationState.UNKNOWN,
                        OperationState.ACCEPTED,
                    )
        inspect.isEnabled = storyAuthorized && !busy.get()
        next.isEnabled = storyAuthorized && view.hasNextPage && !busy.get()
        status.text = view?.message ?: "Connect a trusted development session."
        scene.stage(if (storyAuthorized) view.stage else null)
        when (val cue = if (connected) view.cue else null) {
            is DisplayCue.Dialogue -> {
                character.text =
                    NativeCapabilities.fixtureSpeakerName(cue.characterId)
                        ?: view?.stage?.label(cue.characterId)
                        ?: "Character"
                dialogue.text = cue.text
            }
            else -> {
                character.text = "YOUR STORY"
                dialogue.text =
                    if (connected) "Your world awaits. Continue the scene or write a line."
                    else "Enter your private world, then write a line to begin."
            }
        }
    }

    private fun preferenceWork(owner: PreferenceController, action: () -> Unit) {
        if (preferences !== owner || !owner.view().connected || !busy.compareAndSet(false, true))
            return
        render()
        try {
            worker.execute {
                try {
                    if (preferences === owner && owner.view().connected) action()
                } catch (_: Exception) {
                    /* The account controller retains unknown original commands and hides failed reads. */
                } finally {
                    busy.set(false)
                    this.runOnUiThread { render() }
                }
            }
        } catch (_: Exception) {
            busy.set(false)
            render()
        }
    }

    private fun scheduleExpiry(owner: PlayerController?, deadline: Long?) {
        if (owner === expiryOwner && deadline == expiryAt) return
        expiryTask?.let { handler.removeCallbacks(it) }
        expiryTask = null
        expiryOwner = owner
        expiryAt = deadline
        if (owner != null && deadline != null) {
            val task = Runnable {
                if (controller === owner) {
                    expiryTask = null
                    expiryAt = null
                    render()
                }
            }
            expiryTask = task
            handler.postDelayed(task, maxOf(1, deadline - System.currentTimeMillis()))
        }
    }

    private fun showQuote(owner: PlayerController, offer: QuoteOffer) {
        if (controller !== owner || !owner.view().connected || owner.view().quote != offer) return
        val text = owner.confirmationText()
        confirmation?.dismiss()
        val dialog =
            AlertDialog.Builder(this)
                .setTitle("Confirm ${offer.acceptance.creditUnits} DreamEcho credit(s)")
                .setMessage(text)
                .setNegativeButton("Keep editing", null)
                .setPositiveButton("Confirm and send") { _, _ ->
                    if (controller === owner && owner.view().quote == offer) {
                        line.text.clear()
                        work { current -> current.confirmQuote() }
                    }
                }
                .show()
        confirmation = dialog
        dialog.setOnDismissListener { if (confirmation === dialog) confirmation = null }
        dialog.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
    }

    private fun label(value: String, size: Int, color: Int) =
        TextView(this).apply {
            text = value
            textSize = size.toFloat()
            this.setTextColor(color)
            this.setPadding(0, dp(8), 0, dp(8))
            isSaveEnabled = false
        }

    private fun input(hintText: String) =
        EditText(this).apply {
            hint = hintText
            this.setTextColor(Color.WHITE)
            this.setHintTextColor(Color.rgb(142, 157, 175))
            isSaveEnabled = false
            importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            layoutParams = LinearLayout.LayoutParams(-1, -2)
        }

    private fun button(title: String, action: () -> Unit) =
        Button(this).apply {
            text = title
            isAllCaps = false
            isSaveEnabled = false
            this.setOnClickListener { action() }
        }

    private fun dp(value: Int) = (value * this.resources.displayMetrics.density).toInt()
}
