package com.dreamecho.player

import android.app.Activity
import android.app.AlertDialog
import android.graphics.Color
import android.text.Editable
import android.text.InputFilter
import android.text.TextWatcher
import android.view.View
import android.view.WindowManager
import android.widget.*
import com.dreamecho.player.application.*
import com.dreamecho.player.domain.*

/** Short-lived, unsaved account UI. It never changes a story speaker or a story intent. */
class SettingsDialog(
    private val activity: Activity,
    private val owner: PreferenceController,
    private val dispatch: (() -> Unit) -> Unit,
) {
    private val edits = AccountEditGuard()
    private var closed = false
    private val input =
        EditText(activity).apply {
            hint = "How should your account be addressed?"
            filters = listOf<InputFilter>(InputFilter.LengthFilter(160)).toTypedArray()
            isSaveEnabled = false
            importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO
        }
    private val current = label("Read your current account preference.")
    private val source = label("")
    private val status = label("")
    private val refresh = button("Read current preference") { owner.refresh() }
    private val save = writeButton("Set account address", false)
    private val correct = writeButton("Correct current address", true)
    private val recover = button("Read original command receipt") { owner.recover() }
    private val readSource = button("Read my source") { owner.readSource() }
    private val forget =
        Button(activity).apply {
            text = "Forget current account address"
            isSaveEnabled = false
            isAllCaps = false
            this.setOnClickListener { confirmForget() }
        }
    private var forgetConfirmation: AlertDialog? = null
    private var forgetTarget: PreferenceForgetTarget? = null
    private val dialog: AlertDialog

    init {
        input.addTextChangedListener(
            object : TextWatcher {
                override fun beforeTextChanged(
                    s: CharSequence?,
                    start: Int,
                    count: Int,
                    after: Int,
                ) {}

                override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
                    edits.changed()
                }

                override fun afterTextChanged(s: Editable?) {}
            }
        )
        val panel =
            LinearLayout(activity).apply {
                orientation = LinearLayout.VERTICAL
                this.setPadding(24, 16, 24, 16)
                isSaveEnabled = false
                importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
            }
        for (view in
            listOf(
                current,
                input,
                refresh,
                save,
                correct,
                recover,
                readSource,
                forget,
                source,
                status,
            )) panel.addView(view)
        dialog =
            AlertDialog.Builder(activity)
                .setTitle("DreamEcho account settings")
                .setView(
                    ScrollView(activity).apply {
                        this.addView(panel)
                        isSaveEnabled = false
                    }
                )
                .setNegativeButton("Close", null)
                .create()
        dialog.setOnDismissListener { clear() }
    }

    fun show() {
        dialog.show()
        dialog.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        render()
    }

    fun render() {
        if (closed) return
        val state = owner.view()
        if (!state.connected) {
            close()
            return
        }
        val address = state.current?.address
        val target = forgetTarget
        if (
            target != null &&
                (state.current?.revision != target.revision ||
                    address == null ||
                    address.factId != target.factId ||
                    address.source != target.source)
        )
            dismissForget()
        current.text =
            when {
                address != null -> "Account address: ${address.text}"
                state.current?.revision == 0L -> "No account address has been set."
                state.current?.availability == "cleared" ->
                    "Your account address has been forgotten."
                else -> "Read the current account to display an address."
            }
        source.text =
            state.source?.let { own ->
                "Your explicit source: ${own.text}\nRecorded ${own.recordedAt}"
            } ?: ""
        status.text = state.message
        val idle = !state.reading && state.phase != PreferencePhase.SAVING
        refresh.isEnabled = idle
        val canWrite = idle && state.current != null && state.phase != PreferencePhase.UNKNOWN
        save.isEnabled =
            canWrite &&
                (state.current?.availability in setOf("not_initialized", "cleared") ||
                    address != null)
        correct.isEnabled = canWrite && address != null
        forget.isEnabled = canWrite && address != null
        input.isEnabled = idle
        recover.isEnabled =
            idle && state.phase in setOf(PreferencePhase.UNKNOWN, PreferencePhase.SAVED)
        readSource.isEnabled = idle && address != null
    }

    fun close() {
        clear()
        dialog.dismiss()
    }

    private fun clear() {
        dismissForget()
        closed = true
        edits.dispose()
        input.text.clear()
        current.text = ""
        source.text = ""
        status.text = ""
    }

    private fun dismissForget() {
        forgetTarget = null
        forgetConfirmation?.dismiss()
        forgetConfirmation = null
    }

    private fun confirmForget() {
        val state = owner.view()
        val profile = state.current ?: return
        val address = profile.address ?: return
        if (
            !state.connected ||
                state.reading ||
                state.phase in setOf(PreferencePhase.SAVING, PreferencePhase.UNKNOWN)
        )
            return
        dismissForget()
        val target = PreferenceForgetTarget(address.factId, profile.revision, address.source)
        forgetTarget = target
        val confirmation =
            AlertDialog.Builder(activity)
                .setTitle("Forget this account address?")
                .setMessage(
                    "Remove its source text and stop using this account address. Original operation receipts remain as metadata. Your independent edits stay here."
                )
                .setNegativeButton("Keep address", null)
                .setPositiveButton("Forget address") { _, _ ->
                    val latest = owner.view()
                    val current = latest.current
                    val liveAddress = current?.address
                    if (
                        latest.connected &&
                            !latest.reading &&
                            current != null &&
                            liveAddress != null &&
                            current.revision == target.revision &&
                            liveAddress.factId == target.factId &&
                            liveAddress.source == target.source
                    )
                        dispatch { owner.forget(target) }
                }
                .show()
        forgetConfirmation = confirmation
        confirmation.window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        confirmation.setOnDismissListener {
            if (forgetConfirmation === confirmation) {
                forgetConfirmation = null
                forgetTarget = null
            }
        }
    }

    private fun label(text: String) =
        TextView(activity).apply {
            this.text = text
            this.setTextColor(Color.DKGRAY)
            isSaveEnabled = false
        }

    private fun button(text: String, action: () -> Unit) =
        Button(activity).apply {
            this.text = text
            isSaveEnabled = false
            isAllCaps = false
            this.setOnClickListener { dispatch(action) }
        }

    private fun writeButton(text: String, correction: Boolean) =
        Button(activity).apply {
            this.text = text
            isSaveEnabled = false
            isAllCaps = false
            this.setOnClickListener {
                val frozen = input.text.toString()
                if (!validAddress(frozen))
                    status.text =
                        "Use 1 to 80 characters, without control characters or an all-whitespace value."
                else {
                    val ticket = edits.capture()
                    dispatch {
                        owner.save(frozen, correction)
                        val result = owner.view()
                        val proof = result.receipt
                        activity.runOnUiThread {
                            val latest = owner.view()
                            if (
                                edits.mayClear(ticket, result.phase == PreferencePhase.SAVED) &&
                                    latest.phase == PreferencePhase.SAVED &&
                                    latest.receipt == proof
                            )
                                input.text.clear()
                            render()
                        }
                    }
                }
            }
        }
}
